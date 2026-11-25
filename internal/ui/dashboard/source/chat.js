function renderChatMessages() {
  peerInput.disabled = false;
  document.querySelector('#conversation-form button').disabled = false;
  const messages = conversations.get(selectedPeer);
  document.querySelector('#conversation-state').textContent = text(!selectedPeer ? 'chooseConversation' : conversationFailed || (!messages ? 'loading' : messages.length ? 'messages' : 'noMessages'));
  document.querySelector('#message-compose').hidden = !messages;
  document.querySelector('#message-send').disabled = sendingMessage;
  const signature = JSON.stringify([ language, selectedPeer, messages ]);
  if (messageList.dataset.snapshot === signature) return;
  messageList.dataset.snapshot = signature;
  const atBottom = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight < 80;
  messageList.replaceChildren(...(messages || []).map(message => {
    const article = document.createElement('article');
    article.className = 'message-row';
    const body = document.createElement('p');
    body.className = 'message-body';
    body.textContent = message.body;
    const details = document.createElement('p');
    const status = message.status || 'unknown';
    const mark = status === 'delivered' ? '✓' : status === 'failed' ? '!' : '○';
    details.textContent = [ `${text('from')}: ${message.from}`, `${text('at')}: ${timestamp(message.created_at)}`, `${mark} ${[ 'queued', 'delivered', 'failed' ].includes(status) ? text(status) : status}`, message.path ].filter(Boolean).join(' · ');
    article.append(body, details);
    return article;
  }));
  if (atBottom) messageList.scrollTop = messageList.scrollHeight;
}

document.querySelector('#conversation-form').addEventListener('submit', event => {
  event.preventDefault();
  chooseConversation(peerInput.value);
  pollDomain();
});

document.querySelector('#message-compose').addEventListener('submit', async event => {
  event.preventDefault();
  const peer = selectedPeer;
  const body = messageBody.value;
  if (!peer || !body.trim() || sendingMessage) return;
  if ((new TextEncoder).encode(body).length > 32768) {
    sendState.textContent = text('messageLimit');
    return;
  }
  sendingMessage = true;
  renderMessages();
  sendState.textContent = text('sending');
  try {
    const response = await postSharing('/_beacon/api/messages', {
      recipient: peer,
      body: body
    });
    const message = await response.json();
    if (!message.id || typeof message.body !== 'string') throw new Error('invalid response');
    const messages = conversations.get(peer) || [];
    conversations.set(peer, [ ...messages.filter(item => item.id !== message.id), message ]);
    if (drafts.get(peer) === body) drafts.delete(peer);
    if (selectedPeer === peer) {
      if (messageBody.value === body) messageBody.value = '';
      conversationFailed = false;
      sendState.textContent = text('messageAccepted');
    }
    pollDomain();
  } catch {
    if (selectedPeer === peer) sendState.textContent = text('sendFailed');
  } finally {
    sendingMessage = false;
    renderMessages();
  }
});

window.beaconChat = { render: renderChatMessages };
