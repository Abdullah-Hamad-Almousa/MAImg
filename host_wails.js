(() => {
  const loadRuntime = () => import('./wails/runtime.js')
  const service = 'modelai.website/maiimg/internal/desktop.Service.'
  const call = async (method, ...args) => {
    const { Call } = await loadRuntime()
    return Call.ByName(service + method, ...args)
  }

  window.maiimg = Object.freeze({
    open: () => call('Open'),
    openWebsite: () => call('OpenWebsite'),
    preview: (frame) => call('Preview', frame),
    exportImage: (options) => call('ExportImage', options),
    cancelExport: () => call('CancelExport'),
  })
})()
