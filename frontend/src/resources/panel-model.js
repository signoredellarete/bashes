export function resourcePanelData({ mode = 'host', resourceType = '', parent = null, resource = null, catalog = [], hosts = [] } = {}) {
  const choices = [];
  function collect(nodes) {
    for (const node of nodes) {
      if (node.id !== resource?.id) {
        choices.push({ id: node.id, label: `${node.hostname} (${node.user}@${node.ip || node.hostname}:${node.port})` });
      }
      collect(node.subsystems ?? []);
    }
  }
  collect(hosts);
  const counts = new Map();
  for (const choice of choices) counts.set(choice.label, (counts.get(choice.label) ?? 0) + 1);
  for (const choice of choices) {
    if (counts.get(choice.label) > 1) choice.label += ' · ' + choice.id;
  }
  const editing = mode === 'edit';
  const subsystem = mode === 'subsystem' || (editing && resourceType !== 'host');
  const parentSummary = subsystem && parent
    ? `Parent: ${parent.hostname} (${parent.user}@${parent.ip || parent.hostname})`
    : '';
  return {
    mode,
    displayName: editing ? resource?.hostname : subsystem ? parent?.hostname : '',
    parentId: parent?.id ?? '',
    editId: editing ? resource?.id ?? '' : '',
    subsystem,
    title: editing ? `Edit ${subsystem ? 'subsystem' : 'host'}` : `Add ${subsystem ? 'subsystem' : 'host'}`,
    submitLabel: editing ? 'Save changes' : `Save ${subsystem ? 'subsystem' : 'host'}`,
    parentSummary,
    choices,
    jumpHosts: resource?.jumpHosts ?? [],
    catalog,
    values: {
      type: subsystem ? resource?.type ?? 'vm' : '',
      hostname: resource?.hostname ?? '',
      ip: resource?.ip ?? '',
      port: resource?.port ?? 22,
      user: resource?.user ?? '',
      tags: resource?.tags ?? [],
    },
  };
}
