# EditorV2 preview

Experimental macOS-only workbench using the Code - OSS workbench services
distributed by CodinGame. This is not the Microsoft VS Code binary. Assets
are built locally into the plugin package, not loaded from a CDN. EditorV2
shares the native editor transport and document revision checks, not the
running window, buffers or SFTP channel of Editor.

Install both providers, open two existing text files, edit and save them in
different tabs. Change a file in the terminal before saving to verify the
draft is retained and the write rejected. Compare startup and memory on the
same Mac. Creation, deletion, rename, extension installation and a native
File menu are not part of this first experiment.
