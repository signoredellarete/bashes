export function createResourceSaves({ api, run, find, sessions, closeHost, closeApp, refresh, select, reveal, renderTabs, notify }) {
  async function finish(close, createdId) {
    close();
    await refresh();
    const resource = createdId && find(createdId)?.resource;
    if (resource) {
      select(resource);
      reveal(resource.id);
    }
    renderTabs();
  }

  function submitResource({ mode, parentId, editId, input }) {
    return run(async () => {
      let created;
      if (mode === 'edit') {
        await api.updateResource(editId, input);
        for (const session of sessions(editId)) {
          session.title = session.ordinal > 1 ? `${input.hostname} #${session.ordinal}` : input.hostname;
          session.target = `${input.user}@${input.ip || input.hostname}:${input.port}`;
        }
        notify(`Updated ${input.hostname}.`);
      } else if (mode === 'subsystem') {
        created = await api.addSubsystem(parentId, input);
        notify(`Added ${created.type} ${created.hostname}.`);
      } else {
        created = await api.addHost(input);
        notify(`Added host ${created.hostname}.`);
      }
      await finish(closeHost, created?.id);
    });
  }

  function submitWebApp({ editId, input }) {
    return run(async () => {
      let created;
      if (editId) {
        await api.updateWebApp(editId, input);
        for (const tab of sessions(editId)) {
          tab.title = input.name;
          tab.target = input.connectionMode === 'tunnel' ? `${input.url} via SSH` : input.url;
        }
        notify(`Updated ${input.name}.`);
      } else {
        created = await api.addWebApp(input);
        notify(`Added Web App ${created.name}.`);
      }
      await finish(closeApp, created?.id);
    });
  }
  return { submitResource, submitWebApp };
}
