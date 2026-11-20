'use strict';

/*
 * FishFarm web server (no dependencies, plain Node.js).
 *  - serves the files in ./public
 *  - forwards /api/* to the Go backend, so the browser only talks to one
 *    origin (no CORS setup and no mixed-content problems)
 *
 * Environment variables:
 *   WEB_PORT     port this web app listens on          (default 3000)
 *   BACKEND_URL  where the Go backend is reachable     (default http://127.0.0.1:8081)
 */

const http = require('http');
const fs = require('fs');
const path = require('path');
const { URL } = require('url');

const WEB_PORT = parseInt(process.env.WEB_PORT || '3000', 10);
const BACKEND = new URL(process.env.BACKEND_URL || 'http://127.0.0.1:8081');
const PUBLIC_DIR = path.join(__dirname, 'public');

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
};

function proxyApi(req, res) {
  const options = {
    protocol: BACKEND.protocol,
    hostname: BACKEND.hostname,
    port: BACKEND.port || (BACKEND.protocol === 'https:' ? 443 : 80),
    path: req.url, // keeps /api/... and the query string
    method: req.method,
    headers: { ...req.headers, host: BACKEND.host },
    timeout: 10000,
  };
  const client = BACKEND.protocol === 'https:' ? require('https') : http;
  const upstream = client.request(options, (up) => {
    res.writeHead(up.statusCode || 502, up.headers);
    up.pipe(res);
  });
  upstream.on('timeout', () => upstream.destroy(new Error('backend timeout')));
  upstream.on('error', (err) => {
    if (!res.headersSent) {
      res.writeHead(502, { 'Content-Type': 'application/json' });
    }
    res.end(JSON.stringify({ success: false, message: 'Backend unreachable: ' + err.message }));
  });
  req.pipe(upstream);
}

function serveStatic(req, res) {
  let pathname;
  try {
    pathname = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  } catch (e) {
    res.writeHead(400);
    return res.end('Bad request');
  }
  if (pathname === '/') pathname = '/index.html';

  const filePath = path.normalize(path.join(PUBLIC_DIR, pathname));
  if (filePath !== PUBLIC_DIR && !filePath.startsWith(PUBLIC_DIR + path.sep)) {
    res.writeHead(403);
    return res.end('Forbidden');
  }

  fs.readFile(filePath, (err, data) => {
    if (err) {
      res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' });
      return res.end('Not found');
    }
    res.writeHead(200, {
      'Content-Type': MIME[path.extname(filePath).toLowerCase()] || 'application/octet-stream',
      'Cache-Control': 'no-cache',
    });
    res.end(data);
  });
}

const server = http.createServer((req, res) => {
  if (req.url === '/healthz') {
    res.writeHead(200, { 'Content-Type': 'text/plain' });
    return res.end('ok');
  }
  if (req.url.startsWith('/api/') || req.url === '/api') {
    return proxyApi(req, res);
  }
  if (req.method !== 'GET' && req.method !== 'HEAD') {
    res.writeHead(405);
    return res.end('Method not allowed');
  }
  serveStatic(req, res);
});

server.listen(WEB_PORT, () => {
  console.log('FishFarm web running on http://0.0.0.0:' + WEB_PORT + ' -> backend ' + BACKEND.origin);
});
