'use strict';
// Separate Tizen web service: recover the native engine after a process exit.
var http = require('http');
var os = require('os');
var fs = require('fs');
var timer, server, checking = false, failures = 0, attempts = [];
var state = { started: null, lastHealthy: null, lastAttempt: null,
              failures: 0, attemptsInWindow: 0, lastResult: 'starting' };
var logPath = '/opt/usr/home/owner/apps_rw/DoyolX8he6/data/watchdog.log';

function record(message) {
  state.lastResult = message;
  try {
    if (fs.existsSync(logPath) && fs.statSync(logPath).size > 32768)
      fs.writeFileSync(logPath, '');
    fs.appendFileSync(logPath, new Date().toISOString() + ' ' + message + '\n');
  } catch (_) {}
}

function addresses() {
  var list = ['127.0.0.1'], interfaces = os.networkInterfaces();
  Object.keys(interfaces).forEach(function (name) {
    (interfaces[name] || []).forEach(function (entry) {
      if (!entry.internal && (entry.family === 'IPv4' || entry.family === 4) &&
          list.indexOf(entry.address) < 0) list.push(entry.address);
    });
  });
  return list;
}

function probe(address, done) {
  var finished = false;
  function finish(ok) { if (!finished) { finished = true; done(ok); } }
  var req = http.get({host: address, port: 8090, path: '/echo'}, function (res) {
    var body = '';
    res.on('data', function (part) { body += String(part).slice(0, 128); });
    res.on('end', function () { finish(res.statusCode === 200 && body.indexOf('MatriX') === 0); });
    res.on('error', function () { finish(false); });
  });
  req.setTimeout(2500, function () { req.destroy(); finish(false); });
  req.on('error', function () { finish(false); });
}

function launchEngine() {
  tizen.application.launch('tv.torr.streaming.tizen',
    function () { record('launch request accepted; waiting for health'); },
    function (err) { record('launch rejected: ' + (err && (err.name || err.message) || 'unknown')); });
}

function recoverEngine() {
  // A stopped Go engine cannot reliably be restarted inside its old host.
  // Terminate only our own native service, then request a fresh process.
  tizen.application.getAppsContext(function (contexts) {
    var found = contexts.filter(function (ctx) { return ctx.appId === 'tv.torr.streaming.tizen'; });
    if (!found.length) return launchEngine();
    record('native host is still running; requesting its restart');
    tizen.application.kill(found[0].id, function () {
      record('old native host stopped');
      setTimeout(launchEngine, 1500);
    }, function (err) {
      record('native host stop rejected: ' + (err && (err.name || err.message) || 'unknown'));
    });
  }, function (err) {
    record('cannot inspect native host: ' + (err && (err.name || err.message) || 'unknown'));
  });
}

function check() {
  if (checking) return;
  checking = true;
  var choices = addresses(), pos = 0;
  function next(ok) {
    if (ok) {
      checking = false;
      if (failures) record('healthy after ' + failures + ' failed checks');
      failures = 0; state.failures = 0; state.lastHealthy = new Date().toISOString();
      return;
    }
    if (pos < choices.length) return probe(choices[pos++], next);
    checking = false; state.failures = ++failures;
    if (failures < 3) return;
    var now = Date.now();
    attempts = attempts.filter(function (t) { return now - t < 600000; });
    state.attemptsInWindow = attempts.length;
    if (attempts.length >= 5 || (attempts.length && now - attempts[attempts.length - 1] < 60000)) return;
    attempts.push(now); state.attemptsInWindow = attempts.length;
    state.lastAttempt = new Date(now).toISOString();
    try {
      if (!tizen.application || typeof tizen.application.launch !== 'function')
        return record('launch API unavailable in watchdog');
      record('server unreachable; requesting recovery');
      recoverEngine();
    } catch (err) { record('launch exception: ' + String(err)); }
  }
  next(false);
}

module.exports.onStart = function () {
  state.started = new Date().toISOString();
  record('watchdog started');
  try {
    server = http.createServer(function (req, res) {
      res.writeHead(200, {'Content-Type': 'application/json', 'Cache-Control': 'no-store'});
      res.end(JSON.stringify(state));
    });
    server.listen(18092, '0.0.0.0');
    server.on('error', function (err) { record('status server: ' + err.message); });
  } catch (err) { record('status setup: ' + String(err)); }
  timer = setInterval(check, 5000);
  setTimeout(check, 1000);
};
module.exports.onStop = function () {
  clearInterval(timer);
  if (server) server.close();
  record('watchdog stopped');
};
