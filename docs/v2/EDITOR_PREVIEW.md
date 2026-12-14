# Testing the Editor preview

Download the Bashes desktop artifact and the matching Editor artifact from
the **same Actions run**. Linux amd64 users need the same WebKitGTK ABI
as their working Bashes executable. Extract the Editor artifact ZIP,
then extract its inner tar.gz into the directory shown under
**Plugins > Manage Plugins**. The resulting path must be
`<plugins>/org.bashes.editor/manifest.json`, with the executable and
`ui/` beside the manifest. Reopen Manage Plugins, enable Editor and save.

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
