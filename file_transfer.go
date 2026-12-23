package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"github.com/signoredellarete/bashes/internal/desktop"
	"github.com/signoredellarete/bashes/internal/domain"
	filetransfercore "github.com/signoredellarete/bashes/internal/filetransfer"
	"github.com/signoredellarete/bashes/internal/remotessh"
	"github.com/signoredellarete/bashes/internal/transfer"
	"golang.org/x/crypto/ssh"
)

const (
	transferLocalRootID  = "/local"
	transferRemoteRootID = "/remote"
)

type FileTransferSessionInfo struct {
	SessionID     string `json:"sessionId"`
	ResourceID    string `json:"resourceId"`
	Target        string `json:"target"`
	LocalRoot     string `json:"localRoot"`
	RemoteRoot    string `json:"remoteRoot"`
	RemoteHome    string `json:"remoteHome"`
	RemoteStartID string `json:"remoteStartId"`
}

type FileTransferEntry struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
	Date string `json:"date,omitempty"`
	Lazy bool   `json:"lazy,omitempty"`
}

type FileTransferListInput struct {
	SessionID string `json:"sessionId"`
	ID        string `json:"id"`
}

type FileTransferCreateInput struct {
	SessionID string `json:"sessionId"`
	ParentID  string `json:"parentId"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Data      string `json:"data,omitempty"`
}

type FileTransferRenameInput struct {
	SessionID string `json:"sessionId"`
	ID        string `json:"id"`
	Name      string `json:"name"`
}

type FileTransferDeleteInput struct {
	SessionID string   `json:"sessionId"`
	IDs       []string `json:"ids"`
}

type FileTransferCopyInput struct {
	SessionID       string            `json:"sessionId"`
	IDs             []string          `json:"ids"`
	TargetID        string            `json:"targetId"`
	Move            bool              `json:"move"`
	ConflictActions map[string]string `json:"conflictActions,omitempty"`
}

type FileTransferUploadInput struct {
	SessionID       string            `json:"sessionId"`
	Paths           []string          `json:"paths"`
	TargetID        string            `json:"targetId"`
	Move            bool              `json:"move"`
	ConflictActions map[string]string `json:"conflictActions,omitempty"`
}

type FileTransferConflict struct {
	SourceID string `json:"sourceId"`
	TargetID string `json:"targetId"`
	Name     string `json:"name"`
	Type     string `json:"type"`
}

type FileTransferOpenInput struct {
	SessionID string `json:"sessionId"`
	ID        string `json:"id"`
}

type FileTransferJobInfo = transfer.JobInfo

type FileTransferCancelJobInput struct {
	JobID string `json:"jobId"`
}

type FileTransferDismissJobInput struct {
	JobID string `json:"jobId"`
}

type fileTransferSession struct {
	id         string
	resourceID string
	target     string
	localRoot  string
	remoteRoot string
	remoteHome string
	client     *ssh.Client
	sftp       *sftp.Client
	now        func() time.Time
	mu         sync.Mutex
}

func (a *App) dialSFTPResource(input SSHSessionInput) (*ssh.Client, domain.Endpoint, SSHSessionInput, error) {
	resource, err := a.resourceByID(input.ResourceID)
	if err != nil {
		return nil, resource, input, err
	}

	input, err = a.prepareSessionInput(resource, input)
	if err != nil {
		return nil, resource, input, err
	}
	dialInput := a.resolveSessionKeyPath(input)
	client, err := a.dialResource(resource, dialInput, remotessh.DefaultTimeout)
	if err != nil {
		return nil, resource, input, err
	}
	if err := a.persistPasswordChoice(resource.ID, input); err != nil {
		client.Close()
		return nil, resource, input, err
	}

	return client, resource, input, nil
}

func (a *App) StartFileTransfer(input SSHSessionInput) (FileTransferSessionInfo, error) {
	client, resource, input, err := a.dialSFTPResource(input)
	if err != nil {
		return FileTransferSessionInfo{}, err
	}
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return FileTransferSessionInfo{}, fmt.Errorf("start sftp client: %w", err)
	}

	localRoot, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(localRoot) == "" {
		sftpClient.Close()
		client.Close()
		return FileTransferSessionInfo{}, errors.New("resolve local home directory")
	}
	localRoot, _ = filepath.Abs(localRoot)

	remoteHome, err := sftpClient.Getwd()
	if err != nil || strings.TrimSpace(remoteHome) == "" {
		remoteHome = "."
	}
	remoteHome = path.Clean(remoteHome)
	if resolved, resolveErr := sftpClient.RealPath(remoteHome); resolveErr == nil {
		remoteHome = path.Clean(resolved)
	}

	remoteRoot := "/"
	if resolved, resolveErr := sftpClient.RealPath(remoteRoot); resolveErr == nil {
		remoteRoot = path.Clean(resolved)
	}
	if _, ok := remoteRelativePath(remoteRoot, remoteHome); !ok {
		remoteHome = remoteRoot
	}

	now := a.now()
	sessionID := fmt.Sprintf("files-%d", now.UnixNano())
	session := &fileTransferSession{
		id:         sessionID,
		resourceID: resource.ID,
		target:     fmt.Sprintf("%s@%s:%d", resource.User, sshHost(resource), resource.Port),
		localRoot:  localRoot,
		remoteRoot: remoteRoot,
		remoteHome: remoteHome,
		client:     client,
		sftp:       sftpClient,
		now:        a.now,
	}

	if err := a.transfers.Register(transfer.SessionOptions[*fileTransferSession]{
		ID: sessionID, ResourceID: resource.ID, Value: session,
		Close: func(value *fileTransferSession) {
			_ = value.sftp.Close()
			_ = value.client.Close()
		},
	}); err != nil {
		_ = sftpClient.Close()
		_ = client.Close()
		return FileTransferSessionInfo{}, err
	}

	if auth := authPreferenceFromSessionInput(input); auth != nil && hasExplicitAuth(input) {
		_ = a.service.SetResourceAuth(resource.ID, *auth)
	}

	return session.info(), nil
}

func (a *App) CloseFileTransfer(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	jobs := a.cancelFileTransferJobsForSession(sessionID)
	for _, job := range jobs {
		select {
		case <-job.Done():
		case <-time.After(3 * time.Second):
		}
	}

	if !a.transfers.Stop(sessionID) {
		a.deleteFileTransferJobsForSession(sessionID)
		return nil
	}
	a.deleteFileTransferJobsForSession(sessionID)
	return nil
}

func (a *App) ListFileTransferFiles(input FileTransferListInput) ([]FileTransferEntry, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return nil, err
	}
	entries, err := session.list(input.ID)
	return entries, filetransfercore.PresentError(err)
}

func (a *App) CreateFileTransferItem(input FileTransferCreateInput) (FileTransferEntry, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return FileTransferEntry{}, err
	}
	entry, err := session.create(input)
	return entry, filetransfercore.PresentError(err)
}

func (a *App) RenameFileTransferItem(input FileTransferRenameInput) (FileTransferEntry, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return FileTransferEntry{}, err
	}
	entry, err := session.rename(input)
	return entry, filetransfercore.PresentError(err)
}

func (a *App) DeleteFileTransferItems(input FileTransferDeleteInput) error {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return err
	}
	for _, id := range input.IDs {
		if err := session.remove(id); err != nil {
			return filetransfercore.PresentError(err)
		}
	}
	return nil
}

func (a *App) CheckFileTransferCopyConflicts(input FileTransferCopyInput) ([]FileTransferConflict, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return nil, err
	}
	conflicts, err := session.copyConflicts(input)
	return conflicts, filetransfercore.PresentError(err)
}

func (a *App) CheckFileTransferUploadConflicts(input FileTransferUploadInput) ([]FileTransferConflict, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return nil, err
	}
	conflicts, err := session.uploadConflicts(input)
	return conflicts, filetransfercore.PresentError(err)
}

func (a *App) CopyFileTransferItems(input FileTransferCopyInput) error {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return err
	}
	for _, id := range input.IDs {
		if err := session.copy(id, input.TargetID, input.Move); err != nil {
			return filetransfercore.PresentError(err)
		}
	}
	return nil
}

func (a *App) StartFileTransferCopyJob(input FileTransferCopyInput) (FileTransferJobInfo, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	if len(input.IDs) == 0 {
		return FileTransferJobInfo{}, errors.New("no files selected for transfer")
	}
	if strings.TrimSpace(input.TargetID) == "" {
		return FileTransferJobInfo{}, errors.New("transfer target is required")
	}
	now := a.now()
	job, ctx, err := a.transferJobs.Start(transfer.JobOptions{
		Info: FileTransferJobInfo{
			JobID:      fmt.Sprintf("file-job-%d", now.UnixNano()),
			SessionID:  session.id,
			ResourceID: session.resourceID,
			SourceIDs:  append([]string(nil), input.IDs...),
			TargetID:   input.TargetID,
			Move:       input.Move,
			Status:     "queued",
			StartedAt:  now.Format(time.RFC3339),
		},
	})
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	a.emitFileTransferJob(job, true)

	go a.runFileTransferCopyJob(ctx, session, job, input)
	return job.Snapshot(), nil
}

func (a *App) StartFileTransferUploadJob(input FileTransferUploadInput) (FileTransferJobInfo, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	if len(input.Paths) == 0 {
		return FileTransferJobInfo{}, errors.New("no local files selected for upload")
	}
	if strings.TrimSpace(input.TargetID) == "" {
		return FileTransferJobInfo{}, errors.New("upload target is required")
	}
	if input.Move {
		return FileTransferJobInfo{}, errors.New("moving files dropped from outside Bashes is not supported")
	}

	paths := make([]string, 0, len(input.Paths))
	for _, value := range input.Paths {
		cleaned := strings.TrimSpace(value)
		if cleaned == "" {
			continue
		}
		abs, err := filepath.Abs(cleaned)
		if err != nil {
			return FileTransferJobInfo{}, err
		}
		paths = append(paths, abs)
	}
	if len(paths) == 0 {
		return FileTransferJobInfo{}, errors.New("no valid local files selected for upload")
	}

	now := a.now()
	job, ctx, err := a.transferJobs.Start(transfer.JobOptions{
		Info: FileTransferJobInfo{
			JobID:       fmt.Sprintf("file-job-%d", now.UnixNano()),
			SessionID:   session.id,
			ResourceID:  session.resourceID,
			SourcePaths: paths,
			TargetID:    input.TargetID,
			Move:        input.Move,
			Status:      "queued",
			StartedAt:   now.Format(time.RFC3339),
		},
	})
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	a.emitFileTransferJob(job, true)

	go a.runFileTransferUploadJob(ctx, session, job, paths, input)
	return job.Snapshot(), nil
}

func (a *App) StartFileTransferOpenJob(input FileTransferOpenInput) (FileTransferJobInfo, error) {
	session, err := a.fileTransfer(input.SessionID)
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	scope, rel, err := parseTransferID(input.ID)
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	if rel == "" {
		return FileTransferJobInfo{}, errors.New("select a file to open")
	}
	if err := validateOpenableFile(rel); err != nil {
		return FileTransferJobInfo{}, err
	}

	session.mu.Lock()
	err = session.validateTransferSourcePath(scope, rel)
	var info fs.FileInfo
	if err == nil {
		info, err = session.lstat(scope, rel)
	}
	var localPath string
	if err == nil && scope == "local" {
		localPath, err = session.localPath(rel)
	}
	session.mu.Unlock()
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	if info.IsDir() {
		return FileTransferJobInfo{}, errors.New("folders cannot be opened with an external application")
	}

	if scope == "local" {
		if err := a.openFile(localPath); err != nil {
			return FileTransferJobInfo{}, fmt.Errorf("open file with default application: %w", err)
		}
		return FileTransferJobInfo{Operation: "open", Status: "completed", Current: input.ID}, nil
	}

	now := a.now()
	jobID := fmt.Sprintf("file-open-%d", now.UnixNano())
	openPath := filepath.Join(a.openFileCacheDir, jobID, cacheFileName(rel))
	job, ctx, err := a.transferJobs.Start(transfer.JobOptions{
		OpenPath: openPath,
		Info: FileTransferJobInfo{
			JobID:      jobID,
			SessionID:  session.id,
			ResourceID: session.resourceID,
			SourceIDs:  []string{input.ID},
			Status:     "queued",
			Operation:  "open",
			StartedAt:  now.Format(time.RFC3339),
		},
	})
	if err != nil {
		return FileTransferJobInfo{}, err
	}
	_ = pruneOpenFileCache(a.openFileCacheDir, openFileCacheRetention)
	a.emitFileTransferJob(job, true)

	go a.runFileTransferOpenJob(ctx, session, job, rel)
	return job.Snapshot(), nil
}

func (a *App) ListFileTransferJobs(sessionID string) ([]FileTransferJobInfo, error) {
	return a.transferJobs.InfosForSession(sessionID), nil
}

func (a *App) CancelFileTransferJob(input FileTransferCancelJobInput) error {
	a.transferJobs.Cancel(input.JobID)
	return nil
}

func (a *App) DismissFileTransferJob(input FileTransferDismissJobInput) error {
	return a.transferJobs.Dismiss(input.JobID)
}

func (a *App) fileTransfer(sessionID string) (*fileTransferSession, error) {
	session, found := a.transfers.Get(sessionID)
	if !found {
		return nil, fmt.Errorf("file transfer session %q not found", sessionID)
	}
	return session, nil
}

func (a *App) cancelFileTransferJobsForSession(sessionID string) []*transfer.Job {
	return a.transferJobs.CancelForSession(sessionID)
}

func (a *App) deleteFileTransferJobsForSession(sessionID string) {
	a.transferJobs.DeleteForSession(sessionID)
}

func (a *App) runFileTransferCopyJob(ctx context.Context, session *fileTransferSession, job *transfer.Job, input FileTransferCopyInput) {
	job.Update(func(info *FileTransferJobInfo) {
		info.Status = "running"
	})
	a.emitFileTransferJob(job, true)

	err := session.copyJob(ctx, job, input, func(force bool) {
		a.emitFileTransferJob(job, force)
	})
	a.finishFileTransferJob(job, err)
}

func (a *App) runFileTransferUploadJob(ctx context.Context, session *fileTransferSession, job *transfer.Job, sourcePaths []string, input FileTransferUploadInput) {
	job.Update(func(info *FileTransferJobInfo) {
		info.Status = "running"
	})
	a.emitFileTransferJob(job, true)

	err := session.uploadJob(ctx, job, sourcePaths, input, func(force bool) {
		a.emitFileTransferJob(job, force)
	})
	a.finishFileTransferJob(job, err)
}

func (a *App) runFileTransferOpenJob(ctx context.Context, session *fileTransferSession, job *transfer.Job, remoteRel string) {
	job.Update(func(info *FileTransferJobInfo) {
		info.Status = "running"
		info.Current = transferID("remote", remoteRel)
	})
	a.emitFileTransferJob(job, true)

	openPath := job.OpenPath()
	err := session.downloadRemoteFileWithProgress(ctx, job, remoteRel, openPath, func(force bool) {
		a.emitFileTransferJob(job, force)
	})
	if err == nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		} else if openErr := a.openFile(openPath); openErr != nil {
			err = fmt.Errorf("open file with default application: %w", openErr)
		}
	}
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(openPath))
	}
	a.finishFileTransferJob(job, err)
}

func (a *App) finishFileTransferJob(job *transfer.Job, err error) {
	job.Finish(filetransfercore.PresentError(err))
	a.emitFileTransferJob(job, true)
	a.transferJobs.PruneFinished(job.Snapshot().SessionID, 16)
}

func (a *App) emitFileTransferJob(job *transfer.Job, force bool) {
	if !force && !job.ShouldEmitProgress() {
		return
	}
	a.emitData(desktop.EventFileTransferJob, job.Snapshot())
}

func (s *fileTransferSession) info() FileTransferSessionInfo {
	return FileTransferSessionInfo{
		SessionID:     s.id,
		ResourceID:    s.resourceID,
		Target:        s.target,
		LocalRoot:     s.localRoot,
		RemoteRoot:    s.remoteRoot,
		RemoteHome:    s.remoteHome,
		RemoteStartID: remoteTransferID(s.remoteRoot, s.remoteHome),
	}
}

func (s *fileTransferSession) list(id string) ([]FileTransferEntry, error) {
	scope, rel, err := parseTransferID(id)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	switch scope {
	case "local":
		dir, err := s.localPath(rel)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out := make([]FileTransferEntry, 0, len(entries))
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			out = append(out, entryFromInfo(scope, path.Join(rel, entry.Name()), info))
		}
		return out, nil
	case "remote":
		dir, err := s.remotePath(rel)
		if err != nil {
			return nil, err
		}
		entries, err := s.sftp.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out := make([]FileTransferEntry, 0, len(entries))
		for _, info := range entries {
			out = append(out, entryFromInfo(scope, path.Join(rel, info.Name()), info))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) create(input FileTransferCreateInput) (FileTransferEntry, error) {
	parentScope, parentRel, err := parseTransferID(input.ParentID)
	if err != nil {
		return FileTransferEntry{}, err
	}
	name, err := cleanFileName(input.Name)
	if err != nil {
		return FileTransferEntry{}, err
	}
	itemType := strings.TrimSpace(input.Type)
	if itemType == "" {
		itemType = "file"
	}
	rel := path.Join(parentRel, name)

	s.mu.Lock()
	defer s.mu.Unlock()

	switch parentScope {
	case "local":
		target, err := s.localPathNoFollow(rel)
		if err != nil {
			return FileTransferEntry{}, err
		}
		if itemType == "folder" {
			if err := os.Mkdir(target, 0o755); err != nil {
				return FileTransferEntry{}, err
			}
		} else {
			if err := writeLocalFile(target, input.Data); err != nil {
				return FileTransferEntry{}, err
			}
		}
		info, err := os.Lstat(target)
		if err != nil {
			return FileTransferEntry{}, err
		}
		return entryFromInfo(parentScope, rel, info), nil
	case "remote":
		target, err := s.remotePathNoFollow(rel)
		if err != nil {
			return FileTransferEntry{}, err
		}
		if itemType == "folder" {
			if err := s.sftp.Mkdir(target); err != nil {
				return FileTransferEntry{}, err
			}
		} else {
			if err := s.writeRemoteFile(target, input.Data); err != nil {
				return FileTransferEntry{}, err
			}
		}
		info, err := s.sftp.Lstat(target)
		if err != nil {
			return FileTransferEntry{}, err
		}
		return entryFromInfo(parentScope, rel, info), nil
	default:
		return FileTransferEntry{}, fmt.Errorf("unsupported file transfer scope %q", parentScope)
	}
}

func (s *fileTransferSession) rename(input FileTransferRenameInput) (FileTransferEntry, error) {
	scope, rel, err := parseTransferID(input.ID)
	if err != nil {
		return FileTransferEntry{}, err
	}
	name, err := cleanFileName(input.Name)
	if err != nil {
		return FileTransferEntry{}, err
	}
	parent := path.Dir(rel)
	if parent == "." {
		parent = ""
	}
	newRel := path.Join(parent, name)

	s.mu.Lock()
	defer s.mu.Unlock()

	switch scope {
	case "local":
		oldPath, err := s.localPathNoFollow(rel)
		if err != nil {
			return FileTransferEntry{}, err
		}
		newPath, err := s.localPathNoFollow(newRel)
		if err != nil {
			return FileTransferEntry{}, err
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			return FileTransferEntry{}, err
		}
		info, err := os.Stat(newPath)
		if err != nil {
			return FileTransferEntry{}, err
		}
		return entryFromInfo(scope, newRel, info), nil
	case "remote":
		oldPath, err := s.remotePathNoFollow(rel)
		if err != nil {
			return FileTransferEntry{}, err
		}
		newPath, err := s.remotePathNoFollow(newRel)
		if err != nil {
			return FileTransferEntry{}, err
		}
		if err := s.sftp.Rename(oldPath, newPath); err != nil {
			return FileTransferEntry{}, err
		}
		info, err := s.sftp.Stat(newPath)
		if err != nil {
			return FileTransferEntry{}, err
		}
		return entryFromInfo(scope, newRel, info), nil
	default:
		return FileTransferEntry{}, fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) remove(id string) error {
	scope, rel, err := parseTransferID(id)
	if err != nil {
		return err
	}
	if rel == "" {
		return errors.New("cannot delete file transfer root")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	switch scope {
	case "local":
		target, err := s.localPathNoFollow(rel)
		if err != nil {
			return err
		}
		return os.RemoveAll(target)
	case "remote":
		target, err := s.remotePathNoFollow(rel)
		if err != nil {
			return err
		}
		return s.removeRemote(target, filetransfercore.NewDefaultTraversal(), 0)
	default:
		return fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

type fileTransferCopyPlan struct {
	sourceID    string
	sourceScope string
	sourceRel   string
	targetScope string
	targetRel   string
	size        int64
}

func fileTransferCopyPlans(input FileTransferCopyInput) ([]fileTransferCopyPlan, error) {
	targetScope, targetRel, err := parseTransferID(input.TargetID)
	if err != nil {
		return nil, err
	}

	plans := make([]fileTransferCopyPlan, 0, len(input.IDs))
	for _, sourceID := range input.IDs {
		sourceScope, sourceRel, err := parseTransferID(sourceID)
		if err != nil {
			return nil, err
		}
		if sourceRel == "" {
			return nil, errors.New("cannot transfer file transfer root")
		}
		plan := fileTransferCopyPlan{
			sourceID:    sourceID,
			sourceScope: sourceScope,
			sourceRel:   sourceRel,
			targetScope: targetScope,
			targetRel:   path.Join(targetRel, path.Base(sourceRel)),
		}
		if err := validateCopyDestination(plan.sourceScope, plan.sourceRel, plan.targetScope, plan.targetRel); err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

func (s *fileTransferSession) copyConflicts(input FileTransferCopyInput) ([]FileTransferConflict, error) {
	plans, err := fileTransferCopyPlans(input)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	conflicts := make([]FileTransferConflict, 0)
	for _, plan := range plans {
		if err := s.validateTransferSourcePath(plan.sourceScope, plan.sourceRel); err != nil {
			return nil, err
		}
		exists, err := s.pathExists(plan.targetScope, plan.targetRel)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		info, err := s.lstat(plan.sourceScope, plan.sourceRel)
		if err != nil {
			return nil, err
		}
		itemType := "file"
		if info.IsDir() {
			itemType = "folder"
		}
		conflicts = append(conflicts, FileTransferConflict{
			SourceID: plan.sourceID,
			TargetID: transferID(plan.targetScope, plan.targetRel),
			Name:     path.Base(plan.targetRel),
			Type:     itemType,
		})
	}
	return conflicts, nil
}

func (s *fileTransferSession) uploadConflicts(input FileTransferUploadInput) ([]FileTransferConflict, error) {
	targetScope, targetRel, err := parseTransferID(input.TargetID)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	conflicts := make([]FileTransferConflict, 0)
	for _, sourcePath := range input.Paths {
		sourcePath = strings.TrimSpace(sourcePath)
		if sourcePath == "" {
			continue
		}
		info, err := os.Lstat(sourcePath)
		if err != nil {
			return nil, err
		}
		if err := filetransfercore.ValidateTransferMode(sourcePath, info.Mode()); err != nil {
			return nil, err
		}
		targetRelPath := path.Join(targetRel, filepath.Base(sourcePath))
		exists, err := s.pathExists(targetScope, targetRelPath)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		itemType := "file"
		if info.IsDir() {
			itemType = "folder"
		}
		conflicts = append(conflicts, FileTransferConflict{
			SourceID: sourcePath,
			TargetID: transferID(targetScope, targetRelPath),
			Name:     filepath.Base(sourcePath),
			Type:     itemType,
		})
	}
	return conflicts, nil
}

func (s *fileTransferSession) copy(sourceID string, targetID string, move bool) error {
	sourceScope, sourceRel, err := parseTransferID(sourceID)
	if err != nil {
		return err
	}
	targetScope, targetRel, err := parseTransferID(targetID)
	if err != nil {
		return err
	}
	if sourceRel == "" {
		return errors.New("cannot transfer file transfer root")
	}

	name := path.Base(sourceRel)
	destinationRel := path.Join(targetRel, name)
	if err := validateCopyDestination(sourceScope, sourceRel, targetScope, destinationRel); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.copyItemAtomic(context.Background(), sourceScope, sourceRel, targetScope, destinationRel); err != nil {
		return err
	}
	if move {
		return s.removeUnlocked(sourceScope, sourceRel)
	}
	return nil
}

func (s *fileTransferSession) copyJob(ctx context.Context, job *transfer.Job, input FileTransferCopyInput, emit func(bool)) error {
	plans, err := fileTransferCopyPlans(input)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var total int64
	sizeTraversal := filetransfercore.NewDefaultTraversal()
	for index := range plans {
		if err := s.validateTransferSourcePath(plans[index].sourceScope, plans[index].sourceRel); err != nil {
			return err
		}
		size, err := s.transferSizeUnlockedAt(plans[index].sourceScope, plans[index].sourceRel, sizeTraversal, 0)
		if err != nil {
			return err
		}
		plans[index].size = size
		total += size
	}
	job.Update(func(info *FileTransferJobInfo) {
		info.TotalBytes = total
	})
	emit(true)

	copyTraversal := filetransfercore.NewDefaultTraversal()
	for _, plan := range plans {
		if err := ctx.Err(); err != nil {
			return err
		}
		copied, err := s.copyItemAtomicWithProgress(
			ctx, job, plan.sourceScope, plan.sourceRel, plan.targetScope, plan.targetRel,
			conflictAction(input.ConflictActions, plan.targetScope, plan.targetRel), copyTraversal, emit,
		)
		if err != nil {
			return err
		}
		if !copied {
			job.Update(func(info *FileTransferJobInfo) {
				info.TotalBytes -= plan.size
			})
			emit(true)
			continue
		}
		if input.Move {
			if err := s.removeUnlocked(plan.sourceScope, plan.sourceRel); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *fileTransferSession) uploadJob(ctx context.Context, job *transfer.Job, sourcePaths []string, input FileTransferUploadInput, emit func(bool)) error {
	targetScope, targetRel, err := parseTransferID(input.TargetID)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var total int64
	sizes := make(map[string]int64, len(sourcePaths))
	sizeTraversal := filetransfercore.NewDefaultTraversal()
	for _, sourcePath := range sourcePaths {
		size, err := localAbsoluteTransferSizeAt(sourcePath, sizeTraversal, 0)
		if err != nil {
			return err
		}
		sizes[sourcePath] = size
		total += size
	}
	job.Update(func(info *FileTransferJobInfo) {
		info.TotalBytes = total
	})
	emit(true)

	copyTraversal := filetransfercore.NewDefaultTraversal()
	for _, sourcePath := range sourcePaths {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.Base(sourcePath)
		targetRelPath := path.Join(targetRel, name)
		copied, err := s.copyAbsoluteLocalAtomicWithProgress(
			ctx, job, sourcePath, targetScope, targetRelPath,
			conflictAction(input.ConflictActions, targetScope, targetRelPath), copyTraversal, emit,
		)
		if err != nil {
			return err
		}
		if !copied {
			job.Update(func(info *FileTransferJobInfo) {
				info.TotalBytes -= sizes[sourcePath]
			})
			emit(true)
		}
	}
	return nil
}

func (s *fileTransferSession) copyItemAtomic(ctx context.Context, sourceScope, sourceRel, targetScope, targetRel string) error {
	return s.withAtomicDestination(targetScope, targetRel, func(tempRel string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.copyUnlocked(sourceScope, sourceRel, targetScope, tempRel)
	})
}

func (s *fileTransferSession) copyItemAtomicWithProgress(ctx context.Context, job *transfer.Job, sourceScope, sourceRel, targetScope, targetRel, action string, traversal *filetransfercore.Traversal, emit func(bool)) (bool, error) {
	return s.withAtomicDestinationPolicy(targetScope, targetRel, action, func(tempRel string) error {
		return s.copyUnlockedWithProgress(ctx, job, sourceScope, sourceRel, targetScope, tempRel, traversal, 0, emit)
	})
}

func (s *fileTransferSession) copyAbsoluteLocalAtomicWithProgress(ctx context.Context, job *transfer.Job, sourcePath, targetScope, targetRel, action string, traversal *filetransfercore.Traversal, emit func(bool)) (bool, error) {
	return s.withAtomicDestinationPolicy(targetScope, targetRel, action, func(tempRel string) error {
		return s.copyAbsoluteLocalWithProgress(ctx, job, sourcePath, targetScope, tempRel, traversal, 0, emit)
	})
}

func (s *fileTransferSession) withAtomicDestination(scope, targetRel string, write func(tempRel string) error) error {
	_, err := s.withAtomicDestinationPolicy(scope, targetRel, "", write)
	return err
}

func (s *fileTransferSession) withAtomicDestinationPolicy(scope, targetRel, action string, write func(tempRel string) error) (bool, error) {
	exists, err := s.pathExists(scope, targetRel)
	if err != nil {
		return false, err
	}
	if exists {
		switch action {
		case "skip":
			return false, nil
		case "overwrite":
		default:
			return false, fmt.Errorf("destination already exists: %s", transferID(scope, targetRel))
		}
	}

	now := s.now
	if now == nil {
		now = time.Now
	}
	tempRel := path.Join(
		path.Dir(targetRel),
		fmt.Sprintf(".%s.bashes-partial-%d", path.Base(targetRel), now().UnixNano()),
	)
	committed := false
	defer func() {
		if !committed {
			_ = s.removeUnlocked(scope, tempRel)
		}
	}()

	if err := write(tempRel); err != nil {
		return false, err
	}
	exists, err = s.pathExists(scope, targetRel)
	if err != nil {
		return false, err
	}
	if exists {
		switch action {
		case "skip":
			return false, nil
		case "overwrite":
			if err := s.replacePath(scope, tempRel, targetRel); err != nil {
				return false, err
			}
			committed = true
			return true, nil
		default:
			return false, fmt.Errorf("destination appeared during transfer: %s", transferID(scope, targetRel))
		}
	}
	if err := s.renamePath(scope, tempRel, targetRel); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}

func (s *fileTransferSession) replacePath(scope, temporaryRel, targetRel string) error {
	now := s.now
	if now == nil {
		now = time.Now
	}
	backupRel := path.Join(
		path.Dir(targetRel),
		fmt.Sprintf(".%s.bashes-replaced-%d", path.Base(targetRel), now().UnixNano()),
	)
	return filetransfercore.ReplaceWithBackup(
		temporaryRel,
		targetRel,
		backupRel,
		func(oldRel, newRel string) error { return s.renamePath(scope, oldRel, newRel) },
		func(rel string) error { return s.removeUnlocked(scope, rel) },
	)
}

func conflictAction(actions map[string]string, scope, targetRel string) string {
	action := strings.ToLower(strings.TrimSpace(actions[transferID(scope, targetRel)]))
	if action == "overwrite" || action == "skip" {
		return action
	}
	return ""
}

func (s *fileTransferSession) pathExists(scope, rel string) (bool, error) {
	_, err := s.lstat(scope, rel)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) || os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func (s *fileTransferSession) renamePath(scope, oldRel, newRel string) error {
	switch scope {
	case "local":
		oldPath, err := s.localPathNoFollow(oldRel)
		if err != nil {
			return err
		}
		newPath, err := s.localPathNoFollow(newRel)
		if err != nil {
			return err
		}
		return os.Rename(oldPath, newPath)
	case "remote":
		oldPath, err := s.remotePathNoFollow(oldRel)
		if err != nil {
			return err
		}
		newPath, err := s.remotePathNoFollow(newRel)
		if err != nil {
			return err
		}
		return s.sftp.Rename(oldPath, newPath)
	default:
		return fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) copyUnlocked(sourceScope, sourceRel, targetScope, targetRel string) error {
	if err := s.validateTransferSourcePath(sourceScope, sourceRel); err != nil {
		return err
	}
	return s.copyUnlockedAt(sourceScope, sourceRel, targetScope, targetRel, filetransfercore.NewDefaultTraversal(), 0)
}

func (s *fileTransferSession) copyUnlockedAt(sourceScope, sourceRel, targetScope, targetRel string, traversal *filetransfercore.Traversal, depth int) error {
	info, err := s.lstat(sourceScope, sourceRel)
	if err != nil {
		return err
	}
	if err := traversal.Visit(depth, transferID(sourceScope, sourceRel)); err != nil {
		return err
	}
	if err := filetransfercore.ValidateTransferMode(transferID(sourceScope, sourceRel), info.Mode()); err != nil {
		return err
	}
	if info.IsDir() {
		if err := s.mkdir(targetScope, targetRel); err != nil {
			return err
		}
		children, err := s.listUnlocked(sourceScope, sourceRel)
		if err != nil {
			return err
		}
		for _, child := range children {
			_, childRel, err := parseTransferID(child.ID)
			if err != nil {
				return err
			}
			if err := s.copyUnlockedAt(sourceScope, childRel, targetScope, path.Join(targetRel, path.Base(childRel)), traversal, depth+1); err != nil {
				return err
			}
		}
		return nil
	}

	reader, err := s.openReader(sourceScope, sourceRel)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer, err := s.openWriter(targetScope, targetRel)
	if err != nil {
		return err
	}
	defer writer.Close()
	_, err = io.Copy(writer, reader)
	return err
}

func (s *fileTransferSession) copyUnlockedWithProgress(ctx context.Context, job *transfer.Job, sourceScope, sourceRel, targetScope, targetRel string, traversal *filetransfercore.Traversal, depth int, emit func(bool)) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	info, err := s.lstat(sourceScope, sourceRel)
	if err != nil {
		return err
	}
	if err := traversal.Visit(depth, transferID(sourceScope, sourceRel)); err != nil {
		return err
	}
	if err := filetransfercore.ValidateTransferMode(transferID(sourceScope, sourceRel), info.Mode()); err != nil {
		return err
	}
	job.Update(func(info *FileTransferJobInfo) {
		info.Current = transferID(sourceScope, sourceRel)
	})
	emit(false)

	if info.IsDir() {
		if err := s.mkdir(targetScope, targetRel); err != nil {
			return err
		}
		children, err := s.listUnlocked(sourceScope, sourceRel)
		if err != nil {
			return err
		}
		for _, child := range children {
			_, childRel, err := parseTransferID(child.ID)
			if err != nil {
				return err
			}
			if err := s.copyUnlockedWithProgress(ctx, job, sourceScope, childRel, targetScope, path.Join(targetRel, path.Base(childRel)), traversal, depth+1, emit); err != nil {
				return err
			}
		}
		return nil
	}

	reader, err := s.openReader(sourceScope, sourceRel)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer, err := s.openWriter(targetScope, targetRel)
	if err != nil {
		return err
	}
	defer writer.Close()
	return copyWithProgress(ctx, writer, reader, func(written int64) {
		job.Update(func(info *FileTransferJobInfo) {
			info.TransferredBytes += written
		})
		emit(false)
	})
}

func validateCopyDestination(sourceScope, sourceRel, targetScope, targetRel string) error {
	if sourceScope != targetScope {
		return nil
	}
	sourceRel = cleanRelative(sourceRel)
	targetRel = cleanRelative(targetRel)
	if sourceRel == "" {
		return errors.New("cannot transfer file transfer root")
	}
	if targetRel == sourceRel || strings.HasPrefix(targetRel, strings.TrimRight(sourceRel, "/")+"/") {
		return errors.New("cannot copy an item into itself")
	}
	return nil
}

func (s *fileTransferSession) copyAbsoluteLocalWithProgress(ctx context.Context, job *transfer.Job, sourcePath, targetScope, targetRel string, traversal *filetransfercore.Traversal, depth int, emit func(bool)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(sourcePath)
	if err != nil {
		return err
	}
	if err := traversal.Visit(depth, sourcePath); err != nil {
		return err
	}
	if err := filetransfercore.ValidateTransferMode(sourcePath, info.Mode()); err != nil {
		return err
	}
	job.Update(func(jobInfo *FileTransferJobInfo) {
		jobInfo.Current = sourcePath
	})
	emit(false)

	if info.IsDir() {
		if err := s.mkdir(targetScope, targetRel); err != nil {
			return err
		}
		entries, err := os.ReadDir(sourcePath)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := s.copyAbsoluteLocalWithProgress(ctx, job, filepath.Join(sourcePath, entry.Name()), targetScope, path.Join(targetRel, entry.Name()), traversal, depth+1, emit); err != nil {
				return err
			}
		}
		return nil
	}

	reader, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer, err := s.openWriter(targetScope, targetRel)
	if err != nil {
		return err
	}
	defer writer.Close()
	return copyWithProgress(ctx, writer, reader, func(written int64) {
		job.Update(func(info *FileTransferJobInfo) {
			info.TransferredBytes += written
		})
		emit(false)
	})
}

func (s *fileTransferSession) downloadRemoteFileWithProgress(ctx context.Context, job *transfer.Job, remoteRel, localPath string, emit func(bool)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.validateTransferSourcePath("remote", remoteRel); err != nil {
		return err
	}
	info, err := s.lstat("remote", remoteRel)
	if err != nil {
		return err
	}
	remotePath, err := s.remotePath(remoteRel)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("folders cannot be opened with an external application")
	}
	job.Update(func(jobInfo *FileTransferJobInfo) {
		jobInfo.TotalBytes = info.Size()
		jobInfo.Current = transferID("remote", remoteRel)
	})
	emit(true)

	if err := os.MkdirAll(filepath.Dir(localPath), 0o700); err != nil {
		return fmt.Errorf("create file cache: %w", err)
	}
	tempPath := localPath + ".partial"
	_ = os.Remove(tempPath)
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()

	reader, err := s.sftp.Open(remotePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	copyErr := copyWithProgress(ctx, writer, reader, func(written int64) {
		job.Update(func(jobInfo *FileTransferJobInfo) {
			jobInfo.TransferredBytes += written
		})
		emit(false)
	})
	closeErr := writer.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, localPath); err != nil {
		return err
	}
	committed = true
	return nil
}

func (s *fileTransferSession) transferSizeUnlocked(scope, rel string) (int64, error) {
	if err := s.validateTransferSourcePath(scope, rel); err != nil {
		return 0, err
	}
	return s.transferSizeUnlockedAt(scope, rel, filetransfercore.NewDefaultTraversal(), 0)
}

func (s *fileTransferSession) transferSizeUnlockedAt(scope, rel string, traversal *filetransfercore.Traversal, depth int) (int64, error) {
	info, err := s.lstat(scope, rel)
	if err != nil {
		return 0, err
	}
	if err := traversal.Visit(depth, transferID(scope, rel)); err != nil {
		return 0, err
	}
	if err := filetransfercore.ValidateTransferMode(transferID(scope, rel), info.Mode()); err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return info.Size(), nil
	}
	children, err := s.listUnlocked(scope, rel)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, child := range children {
		_, childRel, err := parseTransferID(child.ID)
		if err != nil {
			return 0, err
		}
		size, err := s.transferSizeUnlockedAt(scope, childRel, traversal, depth+1)
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

func (s *fileTransferSession) listUnlocked(scope string, rel string) ([]FileTransferEntry, error) {
	switch scope {
	case "local":
		dir, err := s.localPath(rel)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out := make([]FileTransferEntry, 0, len(entries))
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			out = append(out, entryFromInfo(scope, path.Join(rel, entry.Name()), info))
		}
		return out, nil
	case "remote":
		dir, err := s.remotePath(rel)
		if err != nil {
			return nil, err
		}
		entries, err := s.sftp.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out := make([]FileTransferEntry, 0, len(entries))
		for _, info := range entries {
			out = append(out, entryFromInfo(scope, path.Join(rel, info.Name()), info))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) removeUnlocked(scope, rel string) error {
	switch scope {
	case "local":
		target, err := s.localPathNoFollow(rel)
		if err != nil {
			return err
		}
		return os.RemoveAll(target)
	case "remote":
		target, err := s.remotePathNoFollow(rel)
		if err != nil {
			return err
		}
		return s.removeRemote(target, filetransfercore.NewDefaultTraversal(), 0)
	default:
		return fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) mkdir(scope, rel string) error {
	switch scope {
	case "local":
		target, err := s.localPath(rel)
		if err != nil {
			return err
		}
		return os.MkdirAll(target, 0o755)
	case "remote":
		target, err := s.remotePath(rel)
		if err != nil {
			return err
		}
		return s.sftp.MkdirAll(target)
	default:
		return fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) openReader(scope, rel string) (io.ReadCloser, error) {
	switch scope {
	case "local":
		target, err := s.localPath(rel)
		if err != nil {
			return nil, err
		}
		return os.Open(target)
	case "remote":
		target, err := s.remotePath(rel)
		if err != nil {
			return nil, err
		}
		return s.sftp.Open(target)
	default:
		return nil, fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) openWriter(scope, rel string) (io.WriteCloser, error) {
	switch scope {
	case "local":
		target, err := s.localPath(rel)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		return os.Create(target)
	case "remote":
		target, err := s.remotePath(rel)
		if err != nil {
			return nil, err
		}
		if err := s.sftp.MkdirAll(path.Dir(target)); err != nil {
			return nil, err
		}
		return s.sftp.Create(target)
	default:
		return nil, fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) removeRemote(target string, traversal *filetransfercore.Traversal, depth int) error {
	if err := traversal.Visit(depth, target); err != nil {
		return err
	}
	info, err := s.sftp.Lstat(target)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return s.sftp.Remove(target)
	}
	entries, err := s.sftp.ReadDir(target)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := s.removeRemote(path.Join(target, entry.Name()), traversal, depth+1); err != nil {
			return err
		}
	}
	return s.sftp.RemoveDirectory(target)
}

func (s *fileTransferSession) localPath(rel string) (string, error) {
	cleaned := cleanRelative(rel)
	target := filepath.Join(s.localRoot, filepath.FromSlash(cleaned))
	absRoot, err := filepath.Abs(s.localRoot)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", err
	}
	resolvedTarget, err := resolveLocalPath(target)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedTarget)
	if err != nil {
		return "", err
	}
	if pathEscapesRoot(relative) {
		return "", errors.New("local path escapes transfer root")
	}
	return resolvedTarget, nil
}

func (s *fileTransferSession) localPathNoFollow(rel string) (string, error) {
	cleaned := cleanRelative(rel)
	if cleaned == "" {
		return s.localPath("")
	}
	absRoot, err := filepath.Abs(s.localRoot)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", err
	}
	target := filepath.Join(s.localRoot, filepath.FromSlash(cleaned))
	resolvedParent, err := resolveLocalPath(filepath.Dir(target))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedParent)
	if err != nil {
		return "", err
	}
	if pathEscapesRoot(relative) {
		return "", errors.New("local path escapes transfer root")
	}
	return filepath.Join(resolvedParent, filepath.Base(target)), nil
}

func (s *fileTransferSession) remotePath(rel string) (string, error) {
	cleaned := cleanRelative(rel)
	target := path.Clean(path.Join(s.remoteRoot, cleaned))
	if _, ok := remoteRelativePath(s.remoteRoot, target); !ok {
		return "", errors.New("remote path escapes transfer root")
	}
	resolvedTarget, err := s.resolveRemotePath(target)
	if err != nil {
		return "", err
	}
	if _, ok := remoteRelativePath(s.remoteRoot, resolvedTarget); !ok {
		return "", errors.New("remote path escapes transfer root through symlink")
	}
	return resolvedTarget, nil
}

func (s *fileTransferSession) remotePathNoFollow(rel string) (string, error) {
	cleaned := cleanRelative(rel)
	if cleaned == "" {
		return s.remotePath("")
	}
	target := path.Clean(path.Join(s.remoteRoot, cleaned))
	if _, ok := remoteRelativePath(s.remoteRoot, target); !ok {
		return "", errors.New("remote path escapes transfer root")
	}
	resolvedParent, err := s.resolveRemotePath(path.Dir(target))
	if err != nil {
		return "", err
	}
	if _, ok := remoteRelativePath(s.remoteRoot, resolvedParent); !ok {
		return "", errors.New("remote path escapes transfer root through symlink")
	}
	return path.Join(resolvedParent, path.Base(target)), nil
}

func (s *fileTransferSession) lstat(scope, rel string) (fs.FileInfo, error) {
	switch scope {
	case "local":
		target, err := s.localPathNoFollow(rel)
		if err != nil {
			return nil, err
		}
		return os.Lstat(target)
	case "remote":
		target, err := s.remotePathNoFollow(rel)
		if err != nil {
			return nil, err
		}
		return s.sftp.Lstat(target)
	default:
		return nil, fmt.Errorf("unsupported file transfer scope %q", scope)
	}
}

func (s *fileTransferSession) validateTransferSourcePath(scope, rel string) error {
	cleaned := cleanRelative(rel)
	if cleaned == "" {
		return errors.New("cannot transfer file transfer root")
	}
	current := ""
	parts := strings.Split(cleaned, "/")
	for index, part := range parts {
		current = path.Join(current, part)
		info, err := s.lstat(scope, current)
		if err != nil {
			return err
		}
		if err := filetransfercore.ValidateTransferMode(transferID(scope, current), info.Mode()); err != nil {
			return err
		}
		if index < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("transfer source parent is not a folder: %s", transferID(scope, current))
		}
	}
	return nil
}

func resolveLocalPath(target string) (string, error) {
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	current := absTarget
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(err, fs.ErrNotExist) && !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

func pathEscapesRoot(relative string) bool {
	return relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator))
}

func (s *fileTransferSession) resolveRemotePath(target string) (string, error) {
	current := target
	var missing []string
	for {
		resolved, err := s.sftp.RealPath(current)
		if err == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = path.Join(resolved, missing[index])
			}
			return path.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := path.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append(missing, path.Base(current))
		current = parent
	}
}

func parseTransferID(id string) (string, string, error) {
	id = path.Clean("/" + strings.TrimSpace(id))
	switch {
	case id == transferLocalRootID:
		return "local", "", nil
	case id == transferRemoteRootID:
		return "remote", "", nil
	case strings.HasPrefix(id, transferLocalRootID+"/"):
		return "local", strings.TrimPrefix(id, transferLocalRootID+"/"), nil
	case strings.HasPrefix(id, transferRemoteRootID+"/"):
		return "remote", strings.TrimPrefix(id, transferRemoteRootID+"/"), nil
	default:
		return "", "", fmt.Errorf("invalid file transfer id %q", id)
	}
}

func transferRootID(scope string) string {
	if scope == "remote" {
		return transferRemoteRootID
	}
	return transferLocalRootID
}

func transferID(scope, rel string) string {
	rel = cleanRelative(rel)
	if rel == "" {
		return transferRootID(scope)
	}
	return transferRootID(scope) + "/" + rel
}

func remoteTransferID(root, target string) string {
	rel, ok := remoteRelativePath(root, target)
	if !ok {
		return transferRemoteRootID
	}
	return transferID("remote", rel)
}

func remoteRelativePath(root, target string) (string, bool) {
	root = path.Clean(root)
	target = path.Clean(target)
	if target == root {
		return "", true
	}
	prefix := strings.TrimRight(root, "/") + "/"
	if !strings.HasPrefix(target, prefix) {
		return "", false
	}
	return strings.TrimPrefix(target, prefix), true
}

func cleanRelative(rel string) string {
	rel = strings.TrimSpace(filepath.ToSlash(rel))
	rel = strings.TrimPrefix(path.Clean("/"+rel), "/")
	if rel == "." {
		return ""
	}
	return rel
}

func cleanFileName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", errors.New("invalid file name")
	}
	return name, nil
}

func entryFromInfo(scope, rel string, info fs.FileInfo) FileTransferEntry {
	entry := FileTransferEntry{
		ID:   transferID(scope, rel),
		Type: "file",
		Size: info.Size(),
		Date: info.ModTime().Format(time.RFC3339),
	}
	if info.IsDir() {
		entry.Type = "folder"
		entry.Lazy = true
		entry.Size = 0
	}
	return entry
}

func copyWithProgress(ctx context.Context, writer io.Writer, reader io.Reader, progress func(int64)) error {
	buffer := make([]byte, 1024*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := reader.Read(buffer)
		if n > 0 {
			written, writeErr := writer.Write(buffer[:n])
			if written > 0 {
				progress(int64(written))
			}
			if writeErr != nil {
				return writeErr
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func localAbsoluteTransferSize(sourcePath string) (int64, error) {
	return localAbsoluteTransferSizeAt(sourcePath, filetransfercore.NewDefaultTraversal(), 0)
}

func localAbsoluteTransferSizeAt(sourcePath string, traversal *filetransfercore.Traversal, depth int) (int64, error) {
	info, err := os.Lstat(sourcePath)
	if err != nil {
		return 0, err
	}
	if err := traversal.Visit(depth, sourcePath); err != nil {
		return 0, err
	}
	if err := filetransfercore.ValidateTransferMode(sourcePath, info.Mode()); err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return info.Size(), nil
	}
	var total int64
	entries, err := os.ReadDir(sourcePath)
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		size, err := localAbsoluteTransferSizeAt(filepath.Join(sourcePath, entry.Name()), traversal, depth+1)
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

func writeLocalFile(target string, data string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	decoded, err := decodeOptionalBase64(data)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(decoded); err != nil {
		_ = file.Close()
		_ = os.Remove(target)
		return err
	}
	return file.Close()
}

func (s *fileTransferSession) writeRemoteFile(target string, data string) error {
	decoded, err := decodeOptionalBase64(data)
	if err != nil {
		return err
	}
	if err := s.sftp.MkdirAll(path.Dir(target)); err != nil {
		return err
	}
	file, err := s.sftp.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return err
	}
	if _, err := file.Write(decoded); err != nil {
		_ = file.Close()
		_ = s.sftp.Remove(target)
		return err
	}
	if err := file.Close(); err != nil {
		_ = s.sftp.Remove(target)
		return err
	}
	return nil
}

func decodeOptionalBase64(data string) ([]byte, error) {
	if strings.TrimSpace(data) == "" {
		return []byte{}, nil
	}
	return base64.StdEncoding.DecodeString(data)
}
