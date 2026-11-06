'use strict';
const assert = require('assert'), fs = require('fs'), vm = require('vm');
let healthy = true, tick, serve, launches = 0, now = 1793100000000, contexts = [], killed = [];
class FakeDate extends Date { constructor(...args) { super(...(args.length ? args : [now])); } static now() { return now; } }
const fakeHttp = {
  get: function (_, callback) {
    const req = { setTimeout: function () {}, destroy: function () {}, on: function (event, fn) {
      if (event === 'error' && !healthy) setImmediate(function () { fn(new Error('refused')); }); return req;
    }};
    if (healthy) setImmediate(function () {
      const res = { statusCode: 200, on: function (event, fn) {
        if (event === 'data') fn('MatriX.147');
        if (event === 'end') fn();
        return res;
      }};
      callback(res);
    });
    return req;
  },
  createServer: function (handler) {
    serve = handler;
    return { listen: function () {}, on: function () {}, close: function () {} };
  }
};
const fakeFs = { existsSync: function () { return false; }, appendFileSync: function () {}, writeFileSync: function () {} };
const sandbox = {
  require: name => name === 'http' ? fakeHttp : name === 'os' ? {networkInterfaces: () => ({})} : fakeFs,
  module: { exports: {} }, tizen: {application: {
    getAppsContext: function (yes) { yes(contexts); },
    kill: function (id, yes) { killed.push(id); yes(); },
    launch: function (_, yes) { launches++; yes(); }
  }},
  Date: FakeDate, setInterval: function (fn) { tick = fn; return 1; },
  clearInterval: function () {}, setTimeout: function (fn, ms) { if (ms === 1500) setImmediate(fn); }, console: console
};
vm.runInNewContext(fs.readFileSync(require('path').join(__dirname, 'service/watchdog.js'), 'utf8'), sandbox);
sandbox.module.exports.onStart();
const wait = () => new Promise(resolve => setImmediate(resolve));
async function step() { tick(); await wait(); }
function state() { let result; serve({}, {writeHead: function(){}, end: s => result = JSON.parse(s)}); return result; }
(async function () {
  await step(); assert.strictEqual(launches, 0); assert(state().lastHealthy);
  healthy = false; await step(); await step(); assert.strictEqual(launches, 0);
  await step(); assert.strictEqual(launches, 1);
  await step(); assert.strictEqual(launches, 1, 'cooldown prevents a launch loop');
  now += 61000; await step(); assert.strictEqual(launches, 2);
  healthy = true; await step(); assert.strictEqual(state().failures, 0);
  contexts = [{appId:'other.app', id:'other'}, {appId:'tv.torr.streaming.tizen', id:'our-native'}];
  healthy = false; now += 61000;
  await step(); await step(); await step(); await wait();
  assert.deepStrictEqual(killed, ['our-native'], 'restart targets only the native TorrServer process');
  assert.strictEqual(launches, 3, 'launches a fresh host after stopping the old one');
  sandbox.module.exports.onStop();
  console.log('Watchdog: health, failure threshold, cooldown and recovery checks passed');
})().catch(e => { console.error(e); process.exitCode = 1; });
