# Remote Editor preview

Cross-platform workbench using the Code - OSS workbench services
distributed by CodinGame. This is not the Microsoft VS Code binary. Assets
are built locally into the plugin package, not loaded from a CDN. Remote Editor
shares the native editor transport and document revision checks, not the
running window, buffers or SFTP channel of Editor.

Remote Editor is the maintained editor preview. The previous Editor is no longer
in the online catalog; users can disable and uninstall it independently.
Update Remote Editor in Manage Plugins after closing its windows.

Packages target macOS universal, Windows amd64/arm64 and Linux amd64/arm64.
On macOS use the native File menu (Command-S / Shift-Command-S); on Windows
and Linux use the workbench File menu (Ctrl-S / Ctrl-Shift-S). Save As can
create a new remote file; an unread existing destination is not overwritten.
Use Rename in the explorer to rename a regular file. Its destination must not
already exist. Open files retain their save-conflict protection after renaming.
Test resizing and maximizing with a long line: horizontal scrolling belongs
inside the editor, not on the outer window. Shell, Python, Go, JSON, YAML,
JavaScript, Markdown and PHP grammars ship with the plugin and require no network.
