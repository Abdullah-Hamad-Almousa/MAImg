(() => {
  const call = async (method, argument) => {
    const message = JSON.stringify({ method, argument })
    const reply = await window.webkit.messageHandlers.maiimg.postMessage(message)
    return JSON.parse(reply)
  }

  window.maiimg = Object.freeze({
    open: () => call('open'),
    openWebsite: () => call('openWebsite'),
    openFeatureRequest: () => call('openFeatureRequest'),
    checkForUpdates: () => call('checkForUpdates'),
    openRelease: (link) => call('openRelease', link),
    preview: (frame) => call('preview', frame),
    exportImage: (options) => call('exportImage', options),
    cancelExport: () => call('cancelExport'),
  })
})()
