require.config({paths:{vs:'vs'}});
require(['vs/editor/editor.main'], async function () {
  const api=window.go.main.Window, $=id=>document.getElementById(id);
  const status=text=>document.querySelector('footer').textContent=String(text);
  const model=monaco.editor.createModel('');
  const view=monaco.editor.create($('code'),{model,theme:'vs-dark',automaticLayout:true,readOnly:true,minimap:{enabled:false}});
  let base='', file='', directory='', busy=false, comparison=null;
  const dirty=()=>model.getValue()!==base;
  function changed(){ $('save').disabled=!dirty()||busy||!!comparison; $('save-as').disabled=!file||busy||!!comparison; api.Dirty(dirty()); }
  model.onDidChangeContent(changed);
  async function action(fn){if(busy)return;busy=true;view.updateOptions({readOnly:true});try{await fn()}catch(err){status(err)}finally{busy=false;view.updateOptions({readOnly:!file});changed()}}
  function confirmAction(question,label){const d=document.querySelector('dialog');$('question').textContent=question;$('discard').textContent=label;d.returnValue='cancel';d.showModal();return new Promise(resolve=>{d.onclose=()=>resolve(d.returnValue==='discard');$('keep').onclick=()=>d.close('cancel');$('discard').onclick=()=>d.close('discard')})}
  function selectFile(path){
    file=path;$('name').textContent=path;
    const name=path.split('/').pop().toLowerCase(), languages=monaco.languages.getLanguages();
    const lang=languages.find(l=>l.filenames?.some(n=>n.toLowerCase()===name)) ??
      languages.find(l=>l.extensions?.some(ext=>name.endsWith(ext.toLowerCase())));
    monaco.editor.setModelLanguage(model,lang?.id??'plaintext');
  }
  async function open(path){if(comparison||(dirty()&&!await confirmAction('Discard unsaved changes and open another file?','Discard changes')))return;const text=await api.Open(path);selectFile(path);base=text;model.setValue(text);base=model.getValue();status('');view.focus()}
  function tree(entries,path){
    const children=document.createElement('ul');
    for(const entry of entries){
      const target=path.replace(/\/$/,'')+'/'+entry.Name;
      const row=document.createElement('li');children.append(row);
      if(entry.Directory){
        const branch=document.createElement('details'), label=document.createElement('summary');
        label.textContent=entry.Name;branch.append(label);row.append(branch);
        let loaded=false;
        branch.ontoggle=async()=>{
          if(!branch.open||loaded)return;loaded=true;
          try{branch.append(tree(await api.List(target),target))}
          catch(err){loaded=false;branch.open=false;status(err)}
        };
      }else{
        const button=document.createElement('button');button.textContent=entry.Name;
        button.onclick=()=>action(()=>open(target));row.append(button);
      }
    }
    return children;
  }
  async function list(path){
    const entries=await api.List(path);directory=path;$('dir').value=path;
    document.querySelector('nav').replaceChildren(tree(entries,path));
  }
  $('up').onclick=()=>action(()=>list(directory.replace(/\/[^/]+\/?$/,'')||'/'));
  $('go').onclick=()=>action(()=>{const p=$('dir').value.trim();if(!p.startsWith('/'))throw Error('Use an absolute directory path');return list(p)});
  $('dir').onkeydown=e=>{if(e.key==='Enter')$('go').click()};
  $('save').onclick=()=>action(async()=>{
    $('file-menu').open=false;
    const text=model.getValue();
    try {await api.Save(text);base=text;status('Saved')}
    catch(err){
      if(!String(err).includes('remote file changed since it was opened'))throw err;
      const current=await api.Compare();
      $('code').hidden=true;$('diff').hidden=false;$('conflict').hidden=false;
      const original=monaco.editor.createModel(current,model.getLanguageId());
      comparison=monaco.editor.createDiffEditor($('diff'),{theme:'vs-dark',automaticLayout:true,readOnly:true});
      comparison.setModel({original,modified:model});
      status('Changed on the server. Nothing was overwritten.');
      $('review').onclick=()=>{comparison.dispose();comparison=null;original.dispose();base=current;$('code').hidden=false;$('diff').hidden=true;$('conflict').hidden=true;changed();view.focus();status('Review your draft before saving.')};
    }
  });
  $('save-as').onclick=()=>action(async()=>{
    $('file-menu').open=false;
    const d=$('destination');$('target').value=file;d.returnValue='cancel';d.showModal();$('target').focus();$('target').select();
    await new Promise(resolve=>d.onclose=resolve);
    if(d.returnValue!=='save')return;
    const target=$('target').value, exists=await api.PrepareSaveAs(target);
    if(exists&&!await confirmAction('Replace the remote file '+target+'?', 'Replace'))return;
    const text=model.getValue();await api.SaveAs(target,text,exists);selectFile(target);base=text;status('Saved');
    if(!exists)await list(target.slice(0,target.lastIndexOf('/'))||'/');
  });
  document.addEventListener('pointerdown',e=>{if(!$('file-menu').contains(e.target))$('file-menu').open=false});
  view.addCommand(monaco.KeyMod.CtrlCmd|monaco.KeyMod.Shift|monaco.KeyCode.KeyS,()=>$('save-as').click());
  view.addCommand(monaco.KeyMod.CtrlCmd|monaco.KeyCode.KeyS,()=>$('save').click());
  await action(async()=>{await list(await api.Home());status('')});
}, error=>document.querySelector('footer').textContent=String(error));
