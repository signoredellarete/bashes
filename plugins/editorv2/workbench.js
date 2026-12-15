import { initialize, getService, IWorkingCopyService } from '@codingame/monaco-vscode-api';
import workbench from '@codingame/monaco-vscode-workbench-service-override';
import explorer from '@codingame/monaco-vscode-explorer-service-override';
import configuration from '@codingame/monaco-vscode-configuration-service-override';
import theme from '@codingame/monaco-vscode-theme-service-override';
import '@codingame/monaco-vscode-theme-defaults-default-extension';
import files, { registerCustomProvider, FileType, FileSystemProviderCapabilities as Caps } from '@codingame/monaco-vscode-files-service-override';
import { URI } from '@codingame/monaco-vscode-api/vscode/vs/base/common/uri';
import { Event } from '@codingame/monaco-vscode-api/vscode/vs/base/common/event';

async function start(){
 const api=window.go.main.Window, folderUri=URI.from({scheme:'sftp',path:await api.Home()});
 const unsupported=()=>{throw Error('Not supported in the EditorV2 preview')};
 registerCustomProvider('sftp',{
   capabilities:Caps.FileReadWrite|Caps.PathCaseSensitive,
   onDidChangeCapabilities:Event.None,onDidChangeFile:Event.None,watch:()=>({dispose(){}}),
   stat:uri=>api.RemoteStat(uri.path),
   readdir:async uri=>(await api.List(uri.path)).map(f=>[f.Name,f.Directory?FileType.Directory:FileType.File]),
   readFile:async uri=>new TextEncoder().encode(await api.ReadDocument(uri.path)),
   writeFile:async(uri,data)=>api.WriteDocument(uri.path,new TextDecoder('utf-8',{fatal:true}).decode(data)),
   delete:unsupported,rename:unsupported,mkdir:unsupported
 });
 const container=document.querySelector('#workbench');container.replaceChildren();
 await initialize({...files(),...configuration(),...theme(),...workbench(),...explorer()},container,{
   workspaceProvider:{workspace:{folderUri},trusted:false,open:async()=>false},
   configurationDefaults:{'workbench.startupEditor':'none','telemetry.telemetryLevel':'off','workbench.editor.enablePreview':false}
 });
 const copies=await getService(IWorkingCopyService);
 copies.onDidChangeDirty(()=>api.Dirty(copies.hasDirty));
}
start().catch(e=>{document.querySelector('#workbench').textContent='EditorV2: '+String(e)});
