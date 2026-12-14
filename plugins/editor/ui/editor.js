require.config({paths:{vs:'vs'}});
require(['vs/editor/editor.main'], async function () {
  const api=window.go.main.Window, $=id=>document.getElementById(id);
  const status=text=>document.querySelector('footer').textContent=String(text);
  const model=monaco.editor.createModel('');
  const view=monaco.editor.create($('code'),{model,theme:'vs-dark',automaticLayout:true,readOnly:true,minimap:{enabled:false}});
  let base='', file='', directory='', busy=false, comparison=null;
  const dirty=()=>model.getValue()!==base;
  function changed(){ $('save').disabled=!dirty()||busy||!!comparison; api.Dirty(dirty()); }
  model.onDidChangeContent(changed);
  async function action(fn){if(busy)return;busy=true;view.updateOptions({readOnly:true});try{await fn()}catch(err){status(err)}finally{busy=false;view.updateOptions({readOnly:!file});changed()}}
  function confirmDiscard(){if(!dirty())return true;const d=document.querySelector('dialog');$('question').textContent='Discard unsaved changes and open another file?';d.showModal();return new Promise(resolve=>{d.onclose=()=>resolve(d.returnValue==='discard');$('keep').onclick=()=>d.close('cancel');$('discard').onclick=()=>d.close('discard')})}
  async function open(path){if(comparison||!await confirmDiscard())return;const text=await api.Open(path);file=path;base=text;model.setValue(text);base=model.getValue();$('name').textContent=path;status('');view.focus()}
  async function list(path){
    const entries=await api.List(path);directory=path;$('dir').value=path;
    const nav=document.querySelector('nav');nav.replaceChildren();
    for(const entry of entries){const button=document.createElement('button');button.textContent=entry.Name+(entry.Directory?'/':'');button.onclick=()=>action(()=>{const target=directory.replace(/\/$/,'')+'/'+entry.Name;return entry.Directory?list(target):open(target)});nav.append(button)}
  }
  $('up').onclick=()=>action(()=>list(directory.replace(/\/[^/]+\/?$/,'')||'/'));
  $('go').onclick=()=>action(()=>{const p=$('dir').value.trim();if(!p.startsWith('/'))throw Error('Use an absolute directory path');return list(p)});
  $('dir').onkeydown=e=>{if(e.key==='Enter')$('go').click()};
  $('save').onclick=()=>action(async()=>{
    const text=model.getValue();
    try {await api.Save(text);base=text;status('Saved')}
    catch(err){
      if(!String(err).includes('remote file changed since it was opened'))throw err;
      const current=await api.Compare();
      $('code').hidden=true;$('diff').hidden=false;$('conflict').hidden=false;
      const original=monaco.editor.createModel(current);
      comparison=monaco.editor.createDiffEditor($('diff'),{theme:'vs-dark',automaticLayout:true,readOnly:true});
      comparison.setModel({original,modified:model});
      status('Changed on the server. Nothing was overwritten.');
      $('review').onclick=()=>{comparison.dispose();comparison=null;original.dispose();base=current;$('code').hidden=false;$('diff').hidden=true;$('conflict').hidden=true;changed();view.focus();status('Review your draft before saving.')};
    }
  });
  view.addCommand(monaco.KeyMod.CtrlCmd|monaco.KeyCode.KeyS,()=>$('save').click());
  await action(async()=>{await list(await api.Home());status('')});
}, error=>document.querySelector('footer').textContent=String(error));
