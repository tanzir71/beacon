// Execute the shipped renderer against actual encrypted-store snapshots supplied
// by TestShownStateMatchesStoredState. The DOM shim observes its real row output;
// it does not reimplement the status reducer or label/freshness expressions.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const input = JSON.parse(fs.readFileSync(0, 'utf8'));
assert.ok(input.cases.length >= 56, 'missing randomized/restart snapshots');
for (const name of ['source/chat.js', 'modules/chat.js']) {
const source = fs.readFileSync(path.join(__dirname, '../ui/dashboard', name), 'utf8');
let current;
const selectors = new Map();
const context = {
  window: {}, peerInput: {}, document: {addEventListener() {}, querySelector(selector) {
    if (!selectors.has(selector)) selectors.set(selector, {addEventListener() {}});
    return selectors.get(selector);
  }},
  conversations: new Map(), selectedPeer: 'recipient',
  conversationFailed: false, sendingMessage: false, language: 'en',
  makeRow: () => ({article: {remove() {}}, body: {}, meta: {}, mailbox: {}}),
  messageList: {dataset: {}, children: [], scrollHeight: 0, scrollTop: 0, clientHeight: 1, insertBefore() {}},
  text: key => input.words[key] || key, timestamp: value => String(value),
  testDelivery: input.delivery,
  Date: class extends Date { static now() { return current.now; } },
};
vm.createContext(context);
// Load each complete production module, then isolate row presentation from
// unrelated attachment/Square/network work. Catalog lookup and rendering stay
// real. Keep the same rows/cache across snapshots, including exact expiry.
new vm.Script(source + `
deliveryWords = testDelivery; deliveryWordLanguage = 'en';
loadSquares = loadDeliveryWords = renderAttachmentControls = renderMessageFiles = renderDeliveryEvidence = () => {};
deliveryRow = makeRow; globalThis.testRows = deliveryRows;
`).runInContext(context, {timeout: 100});
const script = new vm.Script('window.beaconChat.render();');
for (const snapshot of input.cases) {
  current = snapshot;
  context.conversations.set('recipient', [snapshot.message]);
  script.runInContext(context, {timeout: 100});
  const row = context.testRows.get(snapshot.message.id);
  const description = `${snapshot.message.id}: ${snapshot.message.status} at ${snapshot.now}`;
  const fields = row.meta.textContent.split(' · ');
  assert.equal(fields[2], snapshot.label, description);
  assert.equal(fields[3] || '', input.delivery[snapshot.family] || snapshot.family, description);
  assert.equal(row.mailbox.hidden, snapshot.mailbox === '', description);
  if (snapshot.mailbox) assert.ok(row.mailbox.textContent.includes(snapshot.mailbox));
}
console.log(`PASS ${name}: ${input.cases.length} stored-state/real-renderer snapshots`);
}
