# Testing the Editor preview

Download just the Bashes desktop artifact. Open **Plugins > Manage Plugins**,
click **Install** beside Editor, then **Enable** and confirm the permissions.
Bashes selects its platform and Linux WebKitGTK ABI automatically. If the
preview package is still building, use Refresh after that job finishes.
Expired preview assets require a fresh desktop preview. Stable plugin
updates use independent GitHub releases and do not require a Bashes update.

1. Connect an SSH tab, click Editor, navigate to a disposable text file,
   edit it and save. Verify the contents in the terminal.
2. Click Editor again: the same window should return. Another SSH tab on
   the same host should open an independent window.
3. Edit the same file externally before saving. Editor should show a diff
   and leave the remote file untouched until you review and save again.

This preview edits existing regular UTF-8 files up to 4 MiB. Saving requires
the OpenSSH POSIX rename extension and write access to the parent directory.
Use disposable files: replacement preserves ordinary mode bits but does not
preserve hard links, ownership, ACLs or extended attributes. Drafts are held
in memory, not persisted across crashes. Close Editor before quitting Bashes.
