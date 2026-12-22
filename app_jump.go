package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/signoredellarete/bashes/internal/domain"
)

func checkJumpReferences(deleting map[string]struct{}, id, name string, jumps []domain.JumpHost, children []domain.Endpoint) error {
	if _, removed := deleting[id]; removed {
		return nil
	}
	for _, j := range jumps {
		if _, used := deleting[j.ResourceID]; used {
			return fmt.Errorf("resource is used as jump host by %q", name)
		}
	}
	for _, child := range children {
		if err := checkJumpReferences(deleting, child.ID, child.Hostname, child.JumpHosts, child.Subsystems); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) promptJump(target, kind, detail string) (string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(nonce[:])
	reply := make(chan string, 1)
	a.jumpPrompts.Store(id, reply)
	defer a.jumpPrompts.Delete(id)
	if a.runtimeContext() == nil {
		return "", errors.New("jump host needs interactive authentication")
	}
	a.emitData("ssh:jump-prompt", map[string]string{"id": id, "target": target, "kind": kind, "detail": detail})
	defer a.emitData("ssh:jump-dismiss", id)
	select {
	case answer, ok := <-reply:
		if !ok {
			return "", errors.New("jump host login cancelled")
		}
		return answer, nil
	case <-time.After(2 * time.Minute):
		return "", errors.New("jump host login prompt timed out")
	}
}

func (a *App) AnswerJumpPrompt(id string, accepted bool, answer string) {
	if pending, ok := a.jumpPrompts.LoadAndDelete(id); ok {
		reply := pending.(chan string)
		if accepted {
			reply <- answer
		}
		close(reply)
	}
}
