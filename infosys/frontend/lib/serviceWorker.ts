let registration: Promise<ServiceWorkerRegistration> | undefined

export function registerServiceWorker(): Promise<ServiceWorkerRegistration> {
  if (!registration) {
    registration = navigator.serviceWorker.register("/sw.js", {
      scope: "/",
      updateViaCache: "none",
    }).catch((error) => {
      registration = undefined
      throw error
    })
  }
  return registration
}
