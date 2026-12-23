import { initialize, getService, IWorkingCopyService, ICommandService, IWorkbenchLayoutService, INotificationService, IStorageService, IExtensionService, IEditorService } from '@codingame/monaco-vscode-api';
import { StorageScope, StorageTarget } from '@codingame/monaco-vscode-api/vscode/vs/platform/storage/common/storage';
import { Registry } from '@codingame/monaco-vscode-api/vscode/vs/platform/registry/common/platform';
import { Extensions } from '@codingame/monaco-vscode-api/vscode/vs/platform/quickinput/common/quickAccess';
import { filePicker } from './file-search.js';
import languages from '@codingame/monaco-vscode-languages-service-override';
import textmate from '@codingame/monaco-vscode-textmate-service-override';
import dialogs from '@codingame/monaco-vscode-dialogs-service-override';
import models from '@codingame/monaco-vscode-model-service-override';
import workingCopy from '@codingame/monaco-vscode-working-copy-service-override';
import '@codingame/monaco-vscode-shellscript-default-extension';
import '@codingame/monaco-vscode-python-default-extension';
import '@codingame/monaco-vscode-go-default-extension';
import '@codingame/monaco-vscode-json-default-extension';
import '@codingame/monaco-vscode-yaml-default-extension';
import '@codingame/monaco-vscode-javascript-default-extension';
import '@codingame/monaco-vscode-markdown-basics-default-extension';
import '@codingame/monaco-vscode-php-default-extension';
import workbench from '@codingame/monaco-vscode-workbench-service-override';
import explorer from '@codingame/monaco-vscode-explorer-service-override';
import configuration from '@codingame/monaco-vscode-configuration-service-override';
import theme from '@codingame/monaco-vscode-theme-service-override';
import '@codingame/monaco-vscode-theme-defaults-default-extension';
import files, { registerCustomProvider, FileType, FileSystemProviderError, FileSystemProviderErrorCode, FileSystemProviderCapabilities as Caps } from '@codingame/monaco-vscode-files-service-override';
import { URI } from '@codingame/monaco-vscode-api/vscode/vs/base/common/uri';
import { Event } from '@codingame/monaco-vscode-api/vscode/vs/base/common/event';
import { updateBanner } from './update-check.js';

async function start(){
 const api=window.go.main.Window, folderUri=URI.from({scheme:'sftp',path:await api.Home()});
 registerCustomProvider('sftp',{
   capabilities:Caps.FileReadWrite|Caps.PathCaseSensitive,
   onDidChangeCapabilities:Event.None,onDidChangeFile:Event.None,watch:()=>({dispose(){}}),
   stat:async uri=>{const stat=await api.RemoteStat(uri.path);if(stat===null)throw new FileSystemProviderError('Remote file not found',FileSystemProviderErrorCode.FileNotFound);return stat},
   readdir:async uri=>(await api.List(uri.path)).map(f=>[f.Name,f.Directory?FileType.Directory:FileType.File]),
   readFile:async uri=>new TextEncoder().encode(await api.ReadDocument(uri.path)),
   writeFile:async(uri,data,options)=>api.WriteWorkbenchDocument(uri.path,new TextDecoder('utf-8',{fatal:true}).decode(data),options.create,options.overwrite),
   rename:(from,to)=>api.RenameFile(from.path,to.path),
   delete:uri=>api.DeleteFile(uri.path),
   mkdir:()=>{throw Error('Creating remote folders is not supported')}
 });
 const container=document.querySelector('#workbench');container.replaceChildren();
 await initialize({...files(),...configuration(),...theme(),...languages(),...textmate(),...dialogs(),...workbench(),...explorer(),...workingCopy(),...models()},container,{
   workspaceProvider:{workspace:{folderUri},trusted:false,open:async()=>false},
   configurationDefaults:{'workbench.startupEditor':'none','telemetry.telemetryLevel':'off','workbench.editor.enablePreview':false,'window.menuBarVisibility':(await window.runtime.Environment()).platform==='darwin'?'hidden':'visible',
     'files.simpleDialog.enable':true,'files.autoSave':'off','files.hotExit':'off'}
 });
 const copies=await getService(IWorkingCopyService);
 const syncDirty=()=>api.Dirty(copies.hasDirty);
 copies.onDidChangeDirty(syncDirty);
 syncDirty();
 const layout=await getService(IWorkbenchLayoutService);
 new ResizeObserver(()=>layout.layout()).observe(container);
 const commands=await getService(ICommandService), notices=await getService(INotificationService);
 const storage=await getService(IStorageService);
 const extensions=await getService(IExtensionService);
 void extensions.whenInstalledExtensionsRegistered().then(() =>
   storage.store('workbench.activity.showAccounts',false,StorageScope.PROFILE,StorageTarget.USER));
 const editors=await getService(IEditorService);
 Registry.as(Extensions.Quickaccess).registerQuickAccessProvider({
   prefix:'', placeholder:'Search remote files by name', helpEntries:[],
   ctor:class {
     provide(picker) {
       return filePicker(picker, folderUri.path, dir=>api.List(dir),
         path=>editors.openEditor({resource:folderUri.with({path}),options:{pinned:true}}),
         error=>notices.error(String(error)));
     }
   }
 });
 window.runtime.EventsOn('editor:file-command',command=>commands.executeCommand(command).catch(error=>notices.error(String(error))));
 const check=updateBanner(()=>api.AvailableUpdate(),document.querySelector('#update'));
 window.runtime.EventsOn('editor:invoked',check);
 void check();
}
start().catch(e=>{document.querySelector('#workbench').textContent='Remote Editor: '+String(e)});
