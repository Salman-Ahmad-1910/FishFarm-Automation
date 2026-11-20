// Leave apiBase empty when this app is served by server.js (it forwards /api to the backend).
// Only set it if you host these files somewhere else, e.g. 'http://103.172.26.29:8081'
// (then the backend must allow CORS).
window.FISHFARM_CONFIG = {
  apiBase: '',
  pollMs: 4000,
};
