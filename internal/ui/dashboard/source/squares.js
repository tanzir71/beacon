// Public posts use a separate view; ordinary conversations keep their DOM/handlers.
(() => {
    const endpoint = '/_beacon/api/squares', area = document.querySelector('#area-messages');
    const style = document.createElement('link');
    style.rel = 'stylesheet';
    style.href = new URL('squares.css', assetBase);
    document.head.append(style);
    const original = [ ...area.childNodes ], switches = document.createElement('div');
    switches.className = 'squares-switches';
    switches.setAttribute('role', 'group');
    const directButton = document.createElement('button'), publicButton = document.createElement('button');
    directButton.id = 'squares-direct';
    publicButton.id = 'squares-public';
    for (const button of [ directButton, publicButton ]) {
        button.type = 'button';
        button.className = 'mini-button';
        switches.append(button);
    }
    const direct = document.createElement('section');
    direct.id = 'direct-messages';
    direct.setAttribute('aria-labelledby', 'direct-message-title');
    const directTitle = document.createElement('h2');
    directTitle.id = 'direct-message-title';
    direct.append(directTitle, ...original);
    const panel = document.createElement('section');
    panel.id = 'squares-panel';
    panel.hidden = true;
    panel.setAttribute('aria-labelledby', 'squares-title');
    directButton.setAttribute('aria-controls', direct.id);
    publicButton.setAttribute('aria-controls', panel.id);
    const loading = document.createElement('p');
    loading.setAttribute('role', 'status');
    area.replaceChildren(switches, loading, direct, panel);
    const nodes = {};
    function add(tag, key, parent = panel) {
        const item = document.createElement(tag);
        if (key) nodes[key] = item;
        parent.append(item);
        return item;
    }
    add('h2', 'title').id = 'squares-title';
    add('p', 'publicHelp');
    add('p', 'scopeHelp');
    const state = add('p', 'state');
    state.id = 'squares-state';
    state.setAttribute('role', 'status');
    const join = add('form', 'join');
    join.id = 'square-join-form';
    add('label', 'scopeLabel', join).htmlFor = 'square-scope';
    const input = add('input', 'scopeInput', join);
    input.id = 'square-scope';
    input.maxLength = 57;
    input.required = true;
    input.autocomplete = 'off';
    input.spellcheck = false;
    const consentLabel = add('label', 'consentLabel', join);
    consentLabel.className = 'squares-consent';
    const consent = add('input', 'consent', consentLabel);
    consent.type = 'checkbox';
    consent.id = 'square-consent';
    consent.required = true;
    add('span', 'consentText', consentLabel);
    const joinButton = add('button', 'joinButton', join);
    joinButton.type = 'submit';
    joinButton.className = 'mini-button';
    add('h3', 'joinedTitle');
    const joined = add('div', 'joined');
    joined.id = 'squares-joined';
    joined.className = 'squares-joined';
    add('p', 'emptyScopes');
    const current = add('section', 'current');
    current.id = 'square-current';
    current.hidden = true;
    const heading = add('h3', 'currentTitle', current);
    heading.id = 'square-current-title';
    heading.tabIndex = -1;
    const leave = add('button', 'leave', current);
    leave.type = 'button';
    leave.className = 'mini-button';
    leave.id = 'square-leave';
    const compose = add('form', 'compose', current);
    compose.id = 'square-compose';
    add('label', 'bodyLabel', compose).htmlFor = 'square-body';
    const body = add('textarea', 'body', compose);
    body.id = 'square-body';
    body.maxLength = 4096;
    body.rows = 4;
    body.required = true;
    body.setAttribute('aria-describedby', 'square-body-limit');
    add('p', 'bodyLimit', compose).id = 'square-body-limit';
    const send = add('button', 'send', compose);
    send.type = 'submit';
    send.className = 'mini-button';
    send.id = 'square-send';
    add('p', 'acceptanceHelp', current);
    add('p', 'policy', current);
    add('p', 'peers', current);
    add('p', 'emptyPosts', current);
    const posts = add('div', 'posts', current);
    posts.id = 'square-posts';
    const muteDetails = add('details', 'muteDetails');
    add('summary', 'muteSummary', muteDetails);
    add('p', 'muteHelp', muteDetails);
    const mutes = add('div', 'mutes', muteDetails);
    mutes.id = 'square-mutes';
    const catalogs = new Map, loads = new Map, drafts = new Map, rows = new Map, muteRows = new Map, scopeButtons = new Map;
    const hex = value => typeof value === 'string' && /^[a-f0-9]{64}$/.test(value);
    const validScope = value => typeof value === 'string' && /^(network|provider|area):[a-z0-9](?:[a-z0-9-]{0,46}[a-z0-9])?$/.test(value);
    const validSite = (site,scope) => site && site.domain==='beacon/square-site/v1' && site.scope===scope && /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/.test(site.slug||'') && site.slug.length<=512 && typeof site.name==='string' && [...site.name].length<=120 && ['static','php','command'].includes(site.type) && /^[a-f0-9]{32}$/.test(site.nonce||'') && Number.isSafeInteger(site.expires_at) && site.expires_at>0;
    const validCopy = (copy,scope) => copy && copy.domain==='beacon/square-copy/v1' && hex(copy.id)&&hex(copy.signer)&&validSite({...copy,domain:'beacon/square-site/v1',type:'static'},scope)&&Number.isSafeInteger(copy.as_of)&&copy.as_of>0&&Number.isFinite(new Date(copy.as_of*1000).getTime())&&Number.isSafeInteger(copy.bytes)&&copy.bytes>=0;
    const operator = () => {
        try {
            return hex(sessionStorage.getItem('beacon.operator') || '');
        } catch {
            return false;
        }
    };
    let words, wordLanguage = '', view = 'direct', selected = '', snapshot = null, busy = false, timer = 0, controller = null, version = 0, note = null, catalogFailed = false;
    const say = (key, ...args) => (words?.[key] || text('unavailable')).replace(/\{(\d+)\}/g, (match, index) => index < args.length ? String(args[index]) : match);
    const active = () => view === 'public' && activeArea === 'messages' && !document.hidden;
    function stop() {
        clearTimeout(timer);
        timer = 0;
        controller?.abort();
        controller = null;
        version++;
    }
    function remember() {
        if (selected && snapshot?.scopes.includes(selected)) drafts.set(selected, body.value);
    }
    function select(scope) {
        remember();
        selected = scope;
        body.value = drafts.get(scope) || '';
        if (snapshot) snapshot = {
            ...snapshot,
            posts: []
        };
        note = null;
        render();
        refresh(true);
    }
    function setView(value) {
        remember();
        view = value;
        note = null;
        render();
        if (active()) refresh(true); else stop();
    }
    function valid(value, scope) {
        return value && typeof value.enabled === 'boolean' && typeof value.available === 'boolean' && typeof value.allowed === 'boolean' && hex(value.public_key) && Number.isSafeInteger(value.peers) && value.peers >= 0 && value.peers <= 4 && value.max_hops === 3 && value.author_rate === 5 && Array.isArray(value.scopes) && value.scopes.length <= 8 && value.scopes.every(validScope) && new Set(value.scopes).size === value.scopes.length && Array.isArray(value.muted) && value.muted.length <= 256 && value.muted.every(hex) && new Set(value.muted).size === value.muted.length && Array.isArray(value.posts) && value.posts.length <= 50 && new Set(value.posts.map(item => item?.id)).size === value.posts.length && value.posts.every(item => item && hex(item.id) && hex(item.author) && item.scope === scope && typeof item.body === 'string' && item.body.trim() && (new TextEncoder).encode(item.body).length <= 4096 && Number.isSafeInteger(item.created_at) && item.created_at > 0 && Number.isFinite(new Date(item.created_at * 1e3).getTime()) && Number.isSafeInteger(item.hops) && item.hops >= 0 && item.hops <= 3 && (item.site===undefined || validSite(item.site,item.scope)) && (item.copy===undefined || validCopy(item.copy,item.scope)));
    }
    async function checked(response) {
        if (!response.ok) throw new Error((await response.text()).slice(0, 4096) || say('unavailable'));
        return response.json();
    }
    function getWords() {
        const locale = language;
        if (catalogs.has(locale)) {
            words = catalogs.get(locale);
            wordLanguage = locale;
            return;
        }
        if (wordLanguage !== locale) words = null;
        if (loads.has(locale)) return;
        const promise = fetch(new URL('i18n/squares/' + locale + '.json', assetBase), {
            credentials: 'omit',
            redirect: 'error',
            signal: AbortSignal.timeout(8e3)
        }).then(checked).then(table => {
            if (!table || !Object.values(table).every(value => typeof value === 'string' && value)) throw new Error;
            catalogs.set(locale, table);
            if (language === locale) {
                words = table;
                wordLanguage = locale;
                catalogFailed = false;
                render();
                if (active()) refresh(true);
            }
        }).catch(() => {
            if (language === locale) {
                catalogFailed = true;
                render();
            }
        }).finally(() => loads.delete(locale));
        loads.set(locale, promise);
    }
    function noteText() {
        return !note ? '' : note.key ? say(note.key, ...note.args || []) : note.language === language ? note.message : say('unavailable');
    }
    function render() {
        direct.hidden = view !== 'direct';
        panel.hidden = view !== 'public' || !words;
        loading.hidden = view !== 'public' || !!words;
        loading.textContent = text(catalogFailed ? 'unavailable' : 'loading');
        directButton.textContent = words ? say('direct') : text('messages');
        publicButton.textContent = words ? say('title') : text(catalogFailed ? 'unavailable' : 'loading');
        publicButton.disabled = !words;
        directTitle.textContent = words ? say('direct') : text('messages');
        switches.setAttribute('aria-label', words ? say('viewLabel') : text('messages'));
        directButton.setAttribute('aria-pressed', String(view === 'direct'));
        publicButton.setAttribute('aria-pressed', String(view === 'public'));
        if (!words) return;
        nodes.title.textContent = say('title');
        nodes.publicHelp.textContent = say('publicHelp');
        nodes.scopeHelp.textContent = say('scopeHelp');
        nodes.scopeLabel.textContent = say('scopeLabel');
        input.placeholder = say('scopePlaceholder');
        nodes.consentText.textContent = say('consent');
        joinButton.textContent = say('join');
        nodes.joinedTitle.textContent = say('joinedTitle');
        nodes.emptyScopes.textContent = say('emptyScopes');
        nodes.bodyLabel.textContent = say('bodyLabel');
        send.textContent = say('post');
        leave.textContent = say('leave');
        nodes.acceptanceHelp.textContent = say('acceptanceHelp');
        nodes.muteHelp.textContent = say('muteHelp');
        const allowed = operator() && snapshot?.available && snapshot.enabled && !busy;
        input.disabled = !allowed;
        consent.disabled = !allowed;
        joinButton.disabled = !allowed || !validScope(input.value) || !consent.checked || snapshot.scopes.length >= 8 && !snapshot.scopes.includes(input.value);
        state.textContent = noteText() || say(!operator() ? 'operatorOnly' : !snapshot ? 'loading' : !snapshot.enabled ? 'disabled' : snapshot.scopes.length ? 'ready' : 'emptyScopes');
        const names = snapshot?.scopes || [];
        for (const [scope, button] of scopeButtons) if (!names.includes(scope)) {
            button.remove();
            scopeButtons.delete(scope);
        }
        names.forEach((scope, index) => {
            let button = scopeButtons.get(scope);
            if (!button) {
                button = document.createElement('button');
                button.type = 'button';
                button.className = 'mini-button';
                button.addEventListener('click', () => select(scope));
                scopeButtons.set(scope, button);
            }
            button.textContent = scope;
            button.disabled = busy;
            button.setAttribute('aria-pressed', String(scope === selected));
            if (joined.children[index] !== button) joined.insertBefore(button, joined.children[index] || null);
        });
        nodes.emptyScopes.hidden = names.length > 0;
        current.hidden = !selected || !snapshot?.enabled;
        nodes.currentTitle.textContent = selected;
        leave.disabled = !allowed || !selected;
        body.disabled = !allowed || !selected || !snapshot.allowed;
        const used = (new TextEncoder).encode(body.value).length;
        nodes.bodyLimit.textContent = say(used > 4096 ? 'tooLong' : 'bodyLimit', used);
        nodes.bodyLimit.classList.toggle('squares-over-limit', used > 4096);
        send.disabled = body.disabled || !body.value.trim() || used > 4096;
        nodes.policy.textContent = snapshot && !snapshot.allowed ? say('policyBlocked') : '';
        nodes.peers.textContent = snapshot ? say('peers', snapshot.peers) : '';
        const muted = new Set(snapshot?.muted || []), visible = (snapshot?.posts || []).filter(item => item.scope === selected && !muted.has(item.author));
        nodes.emptyPosts.textContent = say('emptyPosts');
        nodes.emptyPosts.hidden = visible.length > 0;
        const ids = new Set(visible.map(item => item.id));
        for (const [id, row] of rows) if (!ids.has(id)) {
            row.article.remove();
            rows.delete(id);
        }
        visible.forEach((item, index) => {
            let row = rows.get(item.id);
            if (!row) {
                row = {
                    article: document.createElement('article'),
                    body: document.createElement('p'),
                    author: document.createElement('code'),
                    meta: document.createElement('p'),
                    mute: document.createElement('button'),
                    open: document.createElement('button'),
                    keep: document.createElement('button')
                };
                row.article.className = 'square-post';
                row.article.dataset.postId = item.id;
                row.mute.type = 'button';
                row.mute.className = 'mini-button';
                row.mute.addEventListener('click', () => muteAuthor(item.author, true));
                row.open.type='button';row.open.className='mini-button';row.open.dataset.action='square-open-site';
                row.open.addEventListener('click',()=>{if(item.author===snapshot?.public_key){location.hash='#sites';return}action(()=>item.copy?keepListing(item):openSite(item))});
                row.keep.type='button';row.keep.className='mini-button';row.keep.dataset.action='square-keep-site';row.keep.addEventListener('click',()=>action(()=>keepListing(item)));
                row.article.append(row.author, row.body, row.meta, row.open, row.keep, row.mute);
                rows.set(item.id, row);
            }
            row.author.textContent = item.author;
            const listing=item.site||item.copy,expired=!!listing&&listing.expires_at<=Date.now()/1000;
            row.body.textContent = item.copy?say('copyListing',item.copy.name||item.copy.slug,timestamp(item.copy.as_of),item.copy.signer):item.site ? say('siteListing',item.site.name||item.site.slug,item.site.scope) : item.body;
            row.open.hidden=!listing;
            row.open.textContent=say(item.author===snapshot.public_key?'siteManage':expired?'siteExpired':item.copy?'copyKeep':'siteOpen');
            row.open.disabled=busy||!snapshot.allowed||expired;
            row.keep.hidden=item.site?.type!=='static'||item.author===snapshot.public_key;row.keep.disabled=busy||!snapshot.allowed||expired;row.keep.textContent=say('copyKeep');
            row.meta.textContent = say('postMeta', timestamp(item.created_at), item.hops);
            row.mute.textContent = say('mute');
            row.mute.setAttribute('aria-label', say('muteAuthor', item.author));
            row.mute.disabled = busy;
            row.mute.hidden = item.author === snapshot.public_key;
            if (posts.children[index] !== row.article) posts.insertBefore(row.article, posts.children[index] || null);
        });
        const mutedAuthors = snapshot?.muted || [];
        nodes.muteSummary.textContent = say('mutedTitle', mutedAuthors.length);
        for (const [author, row] of muteRows) if (!muted.has(author)) {
            row.element.remove();
            muteRows.delete(author);
        }
        mutedAuthors.forEach((author, index) => {
            let row = muteRows.get(author);
            if (!row) {
                row = {
                    element: document.createElement('div'),
                    key: document.createElement('code'),
                    button: document.createElement('button')
                };
                row.element.className = 'square-mute';
                row.key.textContent = author;
                row.button.type = 'button';
                row.button.className = 'mini-button';
                row.button.addEventListener('click', () => muteAuthor(author, false));
                row.element.append(row.key, row.button);
                muteRows.set(author, row);
            }
            row.button.textContent = say('unmute');
            row.button.disabled = busy || !operator() || !snapshot?.available;
            if (mutes.children[index] !== row.element) mutes.insertBefore(row.element, mutes.children[index] || null);
        });
    }
    async function refresh(force = false) {
        if (!active()) {
            stop();
            return;
        }
        if (busy || !words) return;
        if (controller && !force) return;
        stop();
        if (!operator()) {
            snapshot = null;
            render();
            return;
        }
        const currentVersion = version, owned = new AbortController;
        controller = owned;
        const locale = language;
        const timeout = setTimeout(() => owned.abort(), 8e3);
        try {
            let value = await checked(await apiFetch(endpoint, {
                cache: 'no-store',
                signal: owned.signal
            }));
            if (!valid(value, '')) throw new Error(say('unavailable'));
            if (currentVersion !== version || locale !== language) return;
            remember();
            for (const scope of drafts.keys()) if (!value.scopes.includes(scope)) drafts.delete(scope);
            let choice = value.enabled ? value.scopes.includes(selected) ? selected : value.scopes[0] || '' : '';
            if (choice) {
                const page = await checked(await apiFetch(endpoint + '?scope=' + encodeURIComponent(choice), {
                    cache: 'no-store',
                    signal: owned.signal
                }));
                if (!valid(page, choice) || !page.scopes.includes(choice)) throw new Error(say('unavailable'));
                value = page;
            }
            if (currentVersion !== version || locale !== language) return;
            if (choice !== selected) {
                selected = choice;
                body.value = drafts.get(choice) || '';
            }
            snapshot = value;
            if (note?.read) note = null;
        } catch (error) {
            if (currentVersion === version) {
                snapshot = null;
                note = {
                    message: error.message,
                    language: locale,
                    read: true
                };
            }
        } finally {
            clearTimeout(timeout);
            if (currentVersion === version) {
                controller = null;
                render();
                if (active()) timer = setTimeout(() => {
                    timer = 0;
                    refresh();
                }, 2e3);
            }
        }
    }
    async function mutation(action, payload) {
        const status = await checked(await apiFetch('/_beacon/api/status', {
            cache: 'no-store',
            signal: AbortSignal.timeout(8e3)
        }));
        if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('unavailable'));
        const response = await apiFetch(endpoint + '/' + action, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-Beacon-CSRF': status.csrf_token
            },
            body: JSON.stringify(payload),
            signal: AbortSignal.timeout(action==='open-site'?30e3:8e3)
        });
        if (response.status === (action === 'post'||action==='keep-site' ? 202 : action==='open-site'?200:204)||action==='open-site'&&response.status===202) return ['post','open-site','keep-site'].includes(action) ? response.json() : null;
        throw new Error((await response.text()).slice(0, 4096) || say('unavailable'));
    }
    async function openSite(post){
        const site=await mutation('open-site',{id:post.id});
        if(site.automatic===true){if(site.peer!==post.author||site.slug!==post.site.slug||site.scope!==post.scope||site.listing!==post.id)throw new Error(say('unavailable'));location.hash='#sites';await ensureSites();await window.beaconSites.loadPeerSites();window.beaconPeerSites.watchOpen(site);return}
        let url;try{url=new URL(site.launcher_url)}catch{throw new Error(say('unavailable'))}
        const port=Number(url.port);
        if(site.peer!==post.author||site.scope!==post.scope||site.listing!==post.id||site.slug!==post.site.slug||!(site.live===true||site.saved===true&&hex(site.saved_id)&&Number.isSafeInteger(site.saved_at)&&site.saved_at>0)||url.protocol!=='http:'||url.hostname!=='127.0.0.1'||port<7400||port>7999||url.username||url.password||url.pathname!=='/_beacon/launch'||url.search||url.hash||site.gateway_url!==url.origin+'/')throw new Error(say('unavailable'));
        url.searchParams.set('lang',language);const theme=document.documentElement.dataset.beaconTheme;if(['light','dark'].includes(theme))url.searchParams.set('theme',theme);location.assign(url.href);
    }
    async function keepListing(post){
        const job=await mutation('keep-site',{id:post.id});if(!/^[a-f0-9]{32}$/.test(job.id||'')||job.scope!==post.scope||job.listing!==post.id||job.provider!==post.author||job.peer!==(post.copy?.signer||post.author))throw new Error(say('unavailable'));location.hash='#sites';
    }
    async function action(work) {
        if (busy || !operator()) return;
        stop();
        busy = true;
        note = null;
        const locale = language;
        render();
        try {
            await work();
        } catch (error) {
            note = {
                message: error.message,
                language: locale
            };
        } finally {
            busy = false;
            render();
            if (active()) await refresh(true);
        }
    }
    async function muteAuthor(author, muted) {
        await action(async () => {
            await mutation('mute', {
                author: author,
                muted: muted
            });
            if (snapshot) {
                snapshot.muted = muted ? [ ...new Set([ ...snapshot.muted, author ]) ] : snapshot.muted.filter(key => key !== author);
                if (muted) snapshot.posts = snapshot.posts.filter(item => item.author !== author);
            }
            note = {
                key: muted ? 'muted' : 'unmuted'
            };
            render();
            if (active()) heading.focus({
                preventScroll: true
            });
        });
    }
    directButton.addEventListener('click', () => setView('direct'));
    publicButton.addEventListener('click', () => setView('public'));
    input.addEventListener('input', render);
    consent.addEventListener('change', render);
    body.addEventListener('input', () => {
        remember();
        render();
    });
    join.addEventListener('submit', event => {
        event.preventDefault();
        if (joinButton.disabled) return;
        const scope = input.value;
        action(async () => {
            await mutation('join', {
                scope: scope,
                confirmed: true
            });
            remember();
            selected = scope;
            body.value = drafts.get(scope) || '';
            input.value = '';
            consent.checked = false;
            note = {
                key: 'joined',
                args: [ scope ]
            };
        });
    });
    leave.addEventListener('click', () => {
        if (leave.disabled) return;
        const scope = selected;
        action(async () => {
            await mutation('leave', {
                scope: scope
            });
            drafts.delete(scope);
            selected = '';
            body.value = '';
            if (snapshot) {
                snapshot.scopes = snapshot.scopes.filter(value => value !== scope);
                snapshot.posts = [];
            }
            note = {
                key: 'left',
                args: [ scope ]
            };
        });
    });
    compose.addEventListener('submit', event => {
        event.preventDefault();
        if (send.disabled) return;
        const scope = selected, content = body.value;
        action(async () => {
            const post = await mutation('post', {
                scope: scope,
                body: content
            });
            if (!post || !hex(post.id) || post.author !== snapshot?.public_key || post.scope !== scope || post.body !== content) throw new Error(say('unavailable'));
            drafts.delete(scope);
            if (selected === scope && body.value === content) body.value = '';
            note = {
                key: 'stored'
            };
        });
    });
    function update() {
        getWords();
        render();
        if (!active()) stop(); else if (!controller && !timer && !busy) refresh();
    }
    window.addEventListener('hashchange', update);
    document.addEventListener('visibilitychange', update);
    new MutationObserver(() => {
        stop();
        note = null;
        update();
    }).observe(document.documentElement, {
        attributes: true,
        attributeFilter: [ 'lang' ]
    });
    window.beaconSquares = {
        render: update,
        direct: () => setView('direct')
    };
    update();
})();
