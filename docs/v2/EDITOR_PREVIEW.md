# Testing the Editor preview

Download just the Bashes desktop artifact. Open **Plugins > Manage Plugins**,
click **Install** beside Editor, then **Enable** and confirm the permissions.
Bashes selects its platform and Linux WebKitGTK ABI automatically. If the
preview package is still building, use Refresh after that job finishes.
Desktop previews on `fix/remote-editor-*` or `feature/remote-editor-*`
use the latest successful plugin build from the same branch. Rebuild the
plugin if its artifacts have expired. Stable plugin
updates use independent GitHub releases and do not require a Bashes update.

1. Connect an SSH tab, click Editor, navigate to a disposable text file,
   edit it and save. Verify the contents in the terminal.
   Edit again and cancel closing the file, then decline to discard changes
   when closing the window. Both actions must preserve the unsaved text.
2. Click Editor again: the same window should return. Another SSH tab on
   the same host should open an independent window.
3. Edit the same file externally before saving. Editor should show a diff
   and leave the remote file untouched until you review and save again.

Expand directories independently in the explorer. Monaco chooses syntax
highlighting from the filename. File > Save As targets a remote path and
switches the current document only after a successful write. Creating a new
destination requires SFTP hard-link support to avoid overwriting a file that
appears during the operation.

This preview edits regular UTF-8 files up to 4 MiB. Saving requires
the OpenSSH POSIX rename extension and write access to the parent directory.
Use disposable files: replacement preserves ordinary mode bits but does not
preserve hard links, ownership, ACLs or extended attributes. Drafts are held
in memory, not persisted across crashes. Close Editor before quitting Bashes.
