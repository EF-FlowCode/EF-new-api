// Harness side of the blue-green probe's stage control (see bluegreen-probe.cjs).
// POSTs one signal and prints the probe's answer once it reaches its next
// checkpoint. Exit 0 with {"reached": ...} or exit 1 with {"error": ...}.
const http = require('node:http');
const signal = process.argv[2];
const deadline = Date.now() + 60000;
function attempt() {
  const req = http.request({host: '127.0.0.1', port: 9100, path: '/stage/' + signal, method: 'POST'}, res => {
    let body = '';
    res.setEncoding('utf8');
    res.on('data', chunk => { body += chunk; });
    res.on('end', () => { process.stdout.write(body); process.exitCode = res.statusCode === 200 ? 0 : 1; });
  });
  req.on('error', error => {
    // Only the first call may race the probe's control port coming up.
    if (error.code === 'ECONNREFUSED' && signal === 'start' && Date.now() < deadline) { setTimeout(attempt, 250); return; }
    process.stdout.write(JSON.stringify({error: 'probe control unreachable: ' + error.code}));
    process.exitCode = 1;
  });
  req.end();
}
attempt();
