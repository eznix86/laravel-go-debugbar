(() => {
    const storageKey = 'laravel-debugbar';
    const boot = window.__debugbar ?? {};
    const prefix = String(boot.prefix ?? '/_debugbar').replace(/\/$/, '');
    const endpoint = `${prefix}/requests/`;
    const stacked = new Set(Array.isArray(boot.stacked) ? boot.stacked : []);
    const views = ['minimized', 'collapsed', 'open'];
    const themes = ['system', 'light', 'dark'];
    const docks = ['bottom', 'left', 'right'];
    const zooms = [1, 2, 4, 8];
    const editors = { vscode: 'VS Code', cursor: 'Cursor', phpstorm: 'PhpStorm', zed: 'Zed', sublime: 'Sublime Text', none: 'None' };
    const levels = ['ERROR', 'WARN', 'INFO', 'DEBUG', 'TRACE'];
    const annotationsOn = boot.features?.annotations === true;
    const minHeight = 120;
    const minWidth = 280;
    const activityTabs = { cache: 'Cache', redis: 'Redis', mail: 'Mail', views: 'Views', http: 'HTTP', notification: 'Notifications', broadcast: 'Broadcasts' };
    const prefersDark = window.matchMedia('(prefers-color-scheme: dark)');
    const saved = JSON.parse(localStorage.getItem(storageKey) || '{}');

    const svg = (body, size = 14) =>
        `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;

    const icons = {
        logo: '<svg width="16" height="16" viewBox="-0.316 -0.316 29.632 29.776" fill="none" aria-hidden="true"><path d="M22.9 16.1275L28.5 13.0164V6.7942L22.9 3.68309L17.3 6.7942V13.0164M28.5 6.7942L22.9 9.90531M17.3 6.7942L22.9 9.90531M17.3 13.0164L22.9 16.1275M17.3 13.0164L6.1 19.2386M11.7 16.1275V3.68309L6.1 0.571979L0.5 3.68309V22.3498L11.7 28.572L22.9 22.3498V16.1275M22.9 16.1275V9.90531M22.9 16.1275L11.7 22.3498M6.1 6.7942V19.2386L11.7 22.3498M0.5 3.68309L6.1 6.7942M11.7 28.572V22.3498M6.1 6.7942L11.7 3.68309" stroke="currentColor" stroke-width="1.8975"/></svg>',
        system: svg('<rect x="3" y="4" width="18" height="12" rx="1"/><path d="M8 20h8M12 16v4"/>', 13),
        light: svg(
            '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>',
            13,
        ),
        dark: svg('<path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11z"/>', 13),
        up: svg('<path d="m6 15 6-6 6 6"/>'),
        down: svg('<path d="m6 9 6 6 6-6"/>'),
        left: svg('<path d="m15 6-6 6 6 6"/>'),
        right: svg('<path d="m9 6 6 6-6 6"/>'),
        minimize: svg('<path d="M5 19h14"/>'),
        expand: svg('<path d="M15 4h5v5M9 20H4v-5M20 4l-6 6M4 20l6-6"/>', 13),
        shrink: svg('<path d="M20 10h-6V4M4 14h6v6M14 10l6-6M10 14l-6 6"/>', 13),
        check: svg('<path d="m5 12 5 5 9-10"/>', 12),
        chevrons: svg('<path d="m7 9 5-5 5 5M7 15l5 5 5-5"/>', 12),
        settings: svg(
            '<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>',
            13,
        ),
        'dock-bottom': svg('<rect x="3" y="4" width="18" height="16" rx="1"/><path d="M3 14h18"/>', 13),
        'dock-left': svg('<rect x="3" y="4" width="18" height="16" rx="1"/><path d="M9 4v16"/>', 13),
        'dock-right': svg('<rect x="3" y="4" width="18" height="16" rx="1"/><path d="M15 4v16"/>', 13),
        annotate: svg('<path d="M4 5h16v11H9l-5 4z"/><path d="M12 8v5M9.5 10.5h5"/>', 13),
        'kind-request': svg('<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/>', 12),
        'kind-measure': svg('<circle cx="12" cy="13" r="8"/><path d="M12 13V9M9 2h6"/>', 12),
        'kind-query': svg('<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>', 12),
        'kind-cache': svg('<path d="M13 2 4 14h7l-1 8 10-13h-7z"/>', 12),
        'kind-http': svg('<path d="M4 8h15M15 4l4 4-4 4M20 16H5M9 12l-4 4 4 4"/>', 12),
        'kind-view': svg('<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/>', 12),
        'kind-mail': svg('<rect x="3" y="5" width="18" height="14" rx="1"/><path d="m3 7 9 6 9-6"/>', 12),
        'kind-notification': svg('<path d="M6 9a6 6 0 0 1 12 0c0 6 2 8 2 8H4s2-2 2-8M10 21h4"/>', 12),
        'kind-broadcast': svg('<circle cx="12" cy="12" r="2"/><path d="M8 8a6 6 0 0 0 0 8M16 8a6 6 0 0 1 0 8M5 5a10 10 0 0 0 0 14M19 5a10 10 0 0 1 0 14"/>', 12),
        'kind-agent': svg('<rect x="4" y="8" width="16" height="12" rx="2"/><path d="M12 8V4M2 13v3M22 13v3M9 13v1M15 13v1M10 17h4"/><circle cx="12" cy="3" r="1"/>', 12),
        'kind-model': svg('<path d="M11 3c.8 4.500 3.5 7.200 8 8-4.500.800-7.200 3.500-8 8-.800-4.500-3.500-7.200-8-8 4.500-.800 7.200-3.500 8-8zM19 3v4M17 5h4"/>', 12),
        'kind-middleware': svg('<path d="M9 2v6M15 2v6M6 8h12v4a6 6 0 0 1-12 0zM12 18v4"/>', 12),
        'kind-handler': svg('<path d="m8 6-6 6 6 6M16 6l6 6-6 6"/>', 12),
        'kind-tool': svg('<path d="M14.5 6.500a4 4 0 0 0-5.3 5L3.500 17.2a2.100 2.100 0 0 0 3 3l5.700-5.700a4 4 0 0 0 5-5.300l-2.600 2.600-2.400-.600-.600-2.400z"/>', 12),
    };

    const state = {
        view: views.includes(saved.view) ? saved.view : saved.open ? 'open' : 'collapsed',
        tab: saved.tab ?? 'request',
        height: saved.height ?? 300,
        theme: themes.includes(saved.theme) ? saved.theme : 'system',
        icon: {
            bottom: saved.icon?.bottom === 'left' || saved.side === 'left' ? 'left' : 'right',
            left: saved.icon?.left === 'top' ? 'top' : 'bottom',
            right: saved.icon?.right === 'top' ? 'top' : 'bottom',
        },
        dock: docks.includes(saved.dock) ? saved.dock : 'bottom',
        width: saved.width ?? 440,
        editor: saved.editor in editors ? saved.editor : null,
        hideEmpty: saved.hideEmpty === true,
        fullscreen: saved.fullscreen === true,
        autoShow: saved.autoShow !== false,
        poll: saved.poll === true,
        sortQueries: saved.sortQueries === 'duration' ? 'duration' : 'time',
        formatSql: saved.formatSql === true,
        zoom: zooms.includes(saved.zoom) ? saved.zoom : 1,
        timelineNames: Number.isFinite(saved.timelineNames) ? saved.timelineNames : null,
        timelineRow: null,
        timelineClosed: new Set(),
        timelineScroll: null,
        onlyDuplicates: false,
        connection: '',
        menuQuery: '',
        history: { items: [], loading: false, error: null, offset: 0, more: false, method: '', ip: '', here: false, confirmClear: false },
        compact: false,
        compactAt: 0,
        longMessages: new Set(),
        collapsed: new Set(),
        results: new Map(),
        forgotten: new Map(),
        logs: null,
        config: null,
        settings: false,
        filter: { q: '', level: '' },
        explains: new Map(),
        expanded: new Set(['props']),
        records: new Map(),
        order: [],
        selected: null,
        menu: false,
        active: null,
        annotations: [],
        picking: false,
        popup: null,
        page: boot.id ?? 0,
    };

    const save = () =>
        localStorage.setItem(
            storageKey,
            JSON.stringify({
                view: state.view,
                tab: state.tab,
                height: state.height,
                theme: state.theme,
                icon: state.icon,
                dock: state.dock,
                width: state.width,
                editor: state.editor,
                hideEmpty: state.hideEmpty,
                fullscreen: state.fullscreen,
                autoShow: state.autoShow,
                poll: state.poll,
                sortQueries: state.sortQueries,
                formatSql: state.formatSql,
                zoom: state.zoom,
                timelineNames: state.timelineNames,
            }),
        );

    function resetSettings() {
        localStorage.removeItem(storageKey);
        Object.assign(state, {
            tab: 'request',
            height: 300,
            theme: 'system',
            icon: { bottom: 'right', left: 'bottom', right: 'bottom' },
            dock: 'bottom',
            width: 440,
            editor: null,
            hideEmpty: false,
            fullscreen: false,
            autoShow: true,
            poll: false,
            sortQueries: 'time',
            formatSql: false,
            zoom: 1,
            timelineNames: null,
        });
        save();
    }

    const escape = (value) => String(value ?? '').replace(/[&<>"']/g, (char) => `&#${char.charCodeAt(0)};`);

    const megabytes = (bytes) => `${(bytes / 1048576).toFixed(bytes < 10485760 ? 1 : 0)} MB`;

    const ms = (value) => (value >= 1000 ? `${(value / 1000).toFixed(2)}s` : `${value.toFixed(value < 10 ? 2 : 0)}ms`);

    const statusClass = (status) => (status >= 500 ? 'is-error' : status >= 400 ? 'is-warning' : 'is-ok');

    const isRequest = (item) => !item.kind || item.kind === 'request';

    const statusOf = (item) => (isRequest(item) ? statusClass(item.status) : item.status === 0 ? 'is-ok' : 'is-error');

    const clock = (timeMs) => (timeMs ? new Date(timeMs).toLocaleTimeString([], { hour12: false }) : '');


    const activity = (record, kind) => (record.activity ?? []).filter((entry) => entry.kind === kind);

    const editor = () => state.editor ?? (boot.editor in editors ? boot.editor : 'vscode');

    function editorUrl(path, line) {
        const file = path.startsWith('/') ? path : `${String(boot.root ?? '').replace(/\/$/, '')}/${path}`;
        const encoded = encodeURI(file);
        switch (editor()) {
            case 'vscode':
                return `vscode://file${encoded}:${line}`;
            case 'cursor':
                return `cursor://file${encoded}:${line}`;
            case 'zed':
                return `zed://file${encoded}:${line}`;
            case 'phpstorm':
                return `phpstorm://open?file=${encodeURIComponent(file)}&line=${line}`;
            case 'sublime':
                return `subl://open?url=${encodeURIComponent(`file://${file}`)}&line=${line}`;
            default:
                return null;
        }
    }

    function fullPath(path, inApp) {
        return inApp && !path.startsWith('/') && boot.root ? `${String(boot.root).replace(/\/$/, '')}/${path}` : path;
    }

    function source(location) {
        const match = /^(.+?)(?::(\d+))?$/.exec(location ?? '');
        if (!match) return `<span>${escape(location)}</span>`;
        match[2] ??= '1';
        const inApp = match[1].startsWith('/') || !/^[^./][^/]*\.[^/]*\//.test(match[1]);
        const url = inApp && (match[1].startsWith('/') || boot.root) ? editorUrl(match[1], match[2]) : null;
        const path = `${fullPath(match[1], inApp)}:${match[2]}`;
        return url
            ? `<a class="dbb-link" href="${escape(url)}" data-copy="${escape(path)}" title="Open in ${escape(editors[editor()])}. Alt+click to copy the path.">${escape(location)}</a>`
            : `<button class="dbb-path" data-copy="${escape(path)}" title="Copy the path">${escape(location)}</button>`;
    }

    async function copyText(text, element) {
        await navigator.clipboard.writeText(text);
        element.dataset.copied = 'true';
        setTimeout(() => element.isConnected && delete element.dataset.copied, 1200);
    }

    const tabsFor = (record) => {
        const counts = { request: null };
        const exceptions = record ? activity(record, 'exceptions').length : 0;
        if (exceptions) counts.exceptions = exceptions;
        counts.queries = record?.queries.length;
        counts.messages = record?.messages.length;
        counts.timeline = record ? timelineItems(record).length : 0;
        if (record?.ai?.length) counts.ai = record.ai.filter((span) => span.parent == null).length;
        if (record?.inertia_props) counts.inertia = null;
        for (const collector of record?.custom ?? []) counts[`custom:${collector.name}`] = collector.entries.length;
        if (record?.session) counts.session = null;
        if (state.logs) counts.logs = state.logs.lines.length;
        if (state.config) counts.config = null;
        if (annotationsOn) counts.annotations = pendingCount();
        for (const kind of Object.keys(activityTabs)) {
            const count = record ? activity(record, kind).length : 0;
            if (count) counts[kind] = count;
        }
        if (state.hideEmpty && record) {
            for (const tab of ['queries', 'messages']) if (!counts[tab]) delete counts[tab];
        }
        return counts;
    };

    const baseTabLabels = { exceptions: 'Exceptions', inertia: 'Inertia', session: 'Session', logs: 'Logs', config: 'Config', annotations: 'Annotations', ai: 'AI', ...activityTabs };
    const tabLabels = new Proxy(baseTabLabels, {
        get: (labels, tab) => labels[tab] ?? (String(tab).startsWith('custom:') ? String(tab).slice(7) : undefined),
    });
    const tabShort = {
        request: 'Req',
        exceptions: 'Err',
        queries: 'SQL',
        messages: 'Log',
        timeline: 'Time',
        ai: 'AI',
        inertia: 'Props',
        cache: 'Cache',
        redis: 'Redis',
        mail: 'Mail',
        views: 'View',
        http: 'HTTP',
        notification: 'Notif',
        broadcast: 'Cast',
        session: 'Sess',
        logs: 'Logs',
        config: 'Conf',
        annotations: 'Notes',
    };

    const root = document.createElement('div');
    root.id = 'laravel-debugbar';
    document.body.appendChild(root);

    const originalFetch = window.fetch.bind(window);

    async function track(id, force = false) {
        if (!id || state.records.has(id)) return;
        state.records.set(id, null);
        state.order.push(id);
        state.order.sort((a, b) => a - b);
        if (state.selected === null || state.autoShow || force) state.selected = id;
        render();

        const response = await originalFetch(endpoint + id, { headers: { Accept: 'application/json' } });
        if (response.ok) state.records.set(id, await response.json());
        else state.records.set(id, { missing: response.status });
        const tracked = state.records.get(id);
        if (tracked?.inertia_component && id > state.page) state.page = id;
        render();
    }

    window.fetch = async (...args) => {
        const response = await originalFetch(...args);
        track(Number(response.headers.get('x-debugbar-id')));
        return response;
    };

    const originalOpen = XMLHttpRequest.prototype.open;
    XMLHttpRequest.prototype.open = function (...args) {
        this.addEventListener('load', () => track(Number(this.getResponseHeader('x-debugbar-id'))));
        return originalOpen.apply(this, args);
    };

    const corner = () =>
        state.dock === 'bottom' ? `bottom-${state.icon.bottom}` : `${state.icon[state.dock]}-${state.dock}`;

    function reserveSpace() {
        const covered = state.view === 'minimized' || (state.view === 'open' && state.fullscreen);
        const size = covered ? 0 : state.dock === 'bottom' ? root.offsetHeight : root.offsetWidth;
        const padded = [document.body, document.querySelector('.laravel-error')].filter(Boolean);
        for (const edge of docks) {
            const property = `padding${edge[0].toUpperCase() + edge.slice(1)}`;
            const padding = edge === state.dock && size ? `${size}px` : '';
            for (const element of padded) element.style[property] = padding;
        }
    }

    function render() {
        const focused = root.contains(document.activeElement) ? document.activeElement.dataset.focusKey : null;
        const caret = focused ? document.activeElement.selectionStart : null;
        draw();
        const again = focused && root.querySelector(`[data-focus-key="${focused}"]`);
        if (again) {
            again.focus({ preventScroll: true });
            if (caret !== null) again.setSelectionRange(caret, caret);
            root.querySelector('.dbb-option.is-active')?.scrollIntoView({ block: 'nearest' });
        } else if (state.menu) focusMenu();
        placeMenu();
        reserveSpace();
        markOverflow();
        placeLayer();
        layoutTimeline();
    }

    function markOverflow() {
        const strip = root.querySelector('.dbb-tabstrip');
        if (!strip) return;
        if (state.dock === 'bottom' && !state.compact && strip.scrollWidth > strip.clientWidth + 1) {
            state.compact = true;
            state.compactAt = window.innerWidth;
            return render();
        }
        if (state.compact && window.innerWidth > state.compactAt + 60) {
            state.compact = false;
            return render();
        }
        const active = strip.querySelector('.is-active');
        if (active && !strip.dataset.placed) {
            strip.scrollLeft = Math.max(0, active.offsetLeft + active.offsetWidth - strip.clientWidth + 32);
            strip.dataset.placed = 'true';
        }
        const hidden = strip.scrollWidth - strip.clientWidth;
        strip.classList.toggle('is-clipped-end', strip.scrollLeft < hidden - 1);
        strip.classList.toggle('is-clipped-start', strip.scrollLeft > 1);
    }

    function draw() {
        const stored = state.records.get(state.selected);
        const record = stored && !stored.missing ? stored : null;
        const counts = tabsFor(record);
        const activeTab = state.tab in counts ? state.tab : 'request';
        const open = state.view === 'open';

        root.className = [
            `is-${state.view}`,
            `is-${corner()}`,
            `is-dock-${state.dock}`,
            state.compact && state.dock === 'bottom' ? 'is-compact' : '',
            state.view === 'open' && state.fullscreen ? 'is-fullscreen' : '',
        ].join(' ');
        root.dataset.mode = state.theme === 'system' ? (prefersDark.matches ? 'dark' : 'light') : state.theme;
        root.style.width = state.dock !== 'bottom' && open && !state.fullscreen ? `${clampWidth(state.width)}px` : '';

        if (state.view === 'minimized') {
            root.innerHTML = badge(record);
            return;
        }

        const brand = `<button class="dbb-brand" data-view="${open ? 'collapsed' : 'open'}" aria-label="Toggle debugbar" title="Laravel Debugbar">${icons.logo}</button>`;
        const tabs = Object.entries(counts)
            .map(
                ([tab, count]) => `<button class="dbb-tab ${open && !state.settings && activeTab === tab ? 'is-active' : ''} ${tab === 'exceptions' ? 'is-alert' : ''}" data-tab="${tab}">
                    <span class="dbb-tab-long">${tabLabels[tab] ?? tab}</span><span class="dbb-tab-short" aria-hidden="true">${tabShort[tab] ?? tabLabels[tab] ?? tab}</span>${count ? `<span class="dbb-badge">${count}</span>` : ''}
                </button>`,
            )
            .join('');
        const minimize = `<button class="dbb-icon" data-view="minimized" aria-label="Minimize debugbar" title="Minimize">${icons.minimize}</button>`;
        const annotate = annotationsOn
            ? `<button class="dbb-icon" data-action="annotate" aria-pressed="${state.picking}" aria-label="Annotate" title="Annotate an element on the page">${icons.annotate}</button>`
            : '';

        if (state.dock !== 'bottom' && !open) {
            root.innerHTML = `
                <div class="dbb-rail">
                    ${brand}
                    ${tabs}
                    <div class="dbb-spacer"></div>
                    ${record ? `<span class="dbb-status ${statusOf(record)}" title="${escape(`${record.method} ${record.uri} · ${ms(record.duration_ms)}`)}">${record.status}</span>` : ''}
                    ${annotate}
                    ${minimize}
                </div>`;
            return;
        }

        const collapseIcon = state.dock === 'bottom' ? (open ? icons.down : icons.up) : icons[state.dock];
        const select = picker(record);
        const controls = `
            ${annotate}
            <button class="dbb-icon" data-action="settings" aria-pressed="${open && state.settings}" aria-label="Settings" title="Settings">${icons.settings}</button>
            <button class="dbb-icon" data-action="fullscreen" aria-pressed="${open && state.fullscreen}" aria-label="${state.fullscreen ? 'Exit full screen' : 'Full screen'}" title="${state.fullscreen ? 'Exit full screen' : 'Full screen'}">${state.fullscreen && open ? icons.shrink : icons.expand}</button>
            ${minimize}
            <button class="dbb-icon" data-view="${open ? 'collapsed' : 'open'}" aria-label="${open ? 'Collapse' : 'Expand'} debugbar">${collapseIcon}</button>`;
        const content = state.settings
            ? settings()
            : activeTab === 'annotations'
              ? annotationsPanel()
              : record
                ? panel(record, activeTab)
                : `<p class="dbb-empty">${missingText(stored)}</p>`;
        const body = open
            ? `<div class="dbb-body" ${state.dock === 'bottom' && !state.fullscreen ? `style="height:${clampHeight(state.height)}px"` : ''}>${content}<div class="dbb-tip" role="tooltip" hidden></div></div>`
            : '';
        const resize = open ? '<div class="dbb-resize" data-resize aria-hidden="true"></div>' : '';

        root.innerHTML =
            state.dock === 'bottom'
                ? `${resize}
                    <div class="dbb-header">
                        ${brand}<div class="dbb-tabstrip">${tabs}</div>
                        <div class="dbb-spacer"></div>
                        ${select}${controls}
                    </div>
                    ${body}`
                : `${resize}
                    <div class="dbb-header">
                        ${brand}
                        <div class="dbb-spacer"></div>
                        ${controls}
                    </div>
                    <div class="dbb-select-row">${select}</div>
                    <div class="dbb-tabs dbb-tabstrip">${tabs}</div>
                    ${body}`;
    }

    function group(label, values, current, key, icon) {
        return `<div class="dbb-group" role="group" aria-label="${label}">${values
            .map(
                (value) =>
                    `<button class="dbb-icon" data-${key}="${value}" aria-pressed="${current === value}" aria-label="${value} ${key}" title="${label}: ${value}">${icon(value)}</button>`,
            )
            .join('')}</div>`;
    }

    function badge(record) {
        const title = record ? `${record.status} ${record.method} ${record.uri} · ${ms(record.duration_ms)}` : 'Laravel Debugbar';
        return `<button class="dbb-minimized" data-status="${record ? statusOf(record) : ''}" data-view="open" data-drag aria-label="Show debugbar" title="${escape(title)}">${icons.logo}</button>`;
    }

    function summary(record) {
        return `<span class="dbb-status ${statusOf(record)}">${record.status}</span>
            <span>${escape(record.method)}</span>
            <span class="dbb-meta-uri" title="${escape(record.uri)}">${escape(record.uri)}</span>
            ${record.route && record.route !== record.uri ? `<span class="dbb-route" title="Route">${escape(record.route)}</span>` : ''}
            <span class="dbb-dot">·</span>
            <span class="dbb-meta-time">${ms(record.duration_ms)}</span>
            ${record.memory_peak_bytes ? `<span class="dbb-meta-memory" title="Peak memory"><span class="dbb-dot">·</span>${megabytes(record.memory_peak_bytes)}</span>` : ''}`;
    }

    function picker(record) {
        const ids = [...state.order].reverse();
        const label = record ? `Request ${record.method} ${record.uri}, ${record.status}` : 'Request';
        return `<div class="dbb-picker">
            <button class="dbb-picker-trigger" data-action="picker" aria-haspopup="listbox" aria-expanded="${state.menu}" aria-label="${escape(label)}">
                <span class="dbb-meta">${record ? summary(record) : '<span>Loading…</span>'}</span>
                ${ids.length > 1 ? `<span class="dbb-count">${ids.length}</span>` : ''}
                ${icons.chevrons}
            </button>
            ${state.menu ? menu() : ''}
        </div>`;
    }

    let historyToken = 0;

    function historyParams(offset) {
        const { method, ip, here } = state.history;
        const params = new URLSearchParams({ limit: '50', offset: String(offset) });
        if (method === 'CLI') params.set('kind', 'command');
        else if (method === 'JOB') params.set('kind', 'job');
        else if (method) params.set('method', method);
        const q = state.menuQuery.trim();
        if (here) params.set('uri', location.pathname);
        else if (q) params.set('uri', `*${q}*`);
        if (ip.trim()) params.set('ip', ip.trim());
        return params;
    }

    async function fetchHistory(append = false) {
        const token = ++historyToken;
        const offset = append ? state.history.items.length : 0;
        state.history.loading = true;
        if (!append) state.history.error = null;
        render();
        const response = await originalFetch(`${endpoint.replace(/\/$/, '')}?${historyParams(offset)}`, {
            headers: { Accept: 'application/json' },
        }).catch(() => null);
        if (token !== historyToken) return;
        state.history.loading = false;
        if (response?.status === 403) state.history.error = 'forbidden';
        else if (!response?.ok) state.history.error = 'failed';
        else {
            const items = await response.json();
            state.history.items = append ? [...state.history.items, ...items] : items;
            state.history.more = items.length === 50;
            if (!menuIds().includes(state.active)) state.active = menuIds()[0] ?? null;
        }
        render();
    }

    let historyTimer = null;

    function refetchHistory() {
        clearTimeout(historyTimer);
        historyTimer = setTimeout(() => fetchHistory(false), 200);
    }

    function localSummaries() {
        return [...state.order]
            .reverse()
            .map((id) => {
                const item = state.records.get(id);
                return item && !item.missing
                    ? { ...item, id, queries: item.queries.length, exceptions: activity(item, 'exceptions').length }
                    : { id, loading: true };
            });
    }

    function historyItems() {
        if (state.history.error === 'failed' || (!state.history.items.length && state.history.loading)) {
            const q = state.menuQuery.trim().toLowerCase();
            return localSummaries().filter((item) => !q || `${item.method} ${item.uri}`.toLowerCase().includes(q));
        }
        return state.history.error ? [] : state.history.items;
    }

    function menuIds() {
        return historyItems().map((item) => item.id);
    }

    function requestBadges(item) {
        return [
            item.exceptions ? `<span class="dbb-pill is-error" title="Exceptions">${item.exceptions} err</span>` : '',
            item.queries ? `<span class="dbb-pill" title="Queries">${item.queries} sql</span>` : '',
        ].join('');
    }

    function historyRow(item) {
        const classes = ['dbb-option', item.id === state.active ? 'is-active' : ''].join(' ');
        const title = [`#${item.id}`, item.method, item.uri, item.ip ? `from ${item.ip}` : '', item.time_ms ? new Date(item.time_ms).toLocaleString() : '']
            .filter(Boolean)
            .join(' ');
        return `<div class="${classes}" role="option" id="dbb-request-${item.id}" data-request="${item.id}" aria-selected="${item.id === state.selected}">
            ${
                item.loading
                    ? '<span class="dbb-option-uri is-loading">Loading…</span>'
                    : `<span class="dbb-status ${statusOf(item)}">${item.status}</span>
                       <span class="dbb-option-method">${escape(item.method)}</span>
                       <span class="dbb-option-uri" title="${escape(title)}">${escape(item.uri)}</span>
                       <span class="dbb-option-badges">${stacked.has(item.id) ? '<span class="dbb-pill" title="Redirected to this page">redirect</span>' : ''}${requestBadges(item)}</span>
                       <span class="dbb-option-time">${item.time_ms ? clock(item.time_ms) : ms(item.duration_ms)}</span>
                       <span class="dbb-option-check">${item.id === state.selected ? icons.check : ''}</span>`
            }
        </div>`;
    }

    function menu() {
        const items = historyItems();
        const { error, loading, more, method, ip, here, confirmClear } = state.history;
        const list =
            error === 'forbidden'
                ? '<p class="dbb-empty">History is not available from this address.</p>'
                : items.length
                  ? items.map(historyRow).join('')
                  : `<p class="dbb-empty">${loading ? 'Loading…' : 'No requests match.'}</p>`;
        return `<div class="dbb-menu">
            <input class="dbb-input dbb-menu-search" type="search" role="combobox" placeholder="${here ? 'This page only' : 'Search URIs, * for any text'}" value="${escape(state.menuQuery)}"
                data-focus-key="menu-search" ${here ? 'disabled' : ''}
                aria-label="Search history" aria-expanded="true" aria-controls="dbb-request-list" aria-activedescendant="${items.some((item) => item.id === state.active) ? `dbb-request-${state.active}` : ''}">
            <div class="dbb-menu-filters">
                <select class="dbb-select" data-history="method" aria-label="Method or kind">
                    ${['', 'GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'CLI', 'JOB']
                        .map((value) => `<option value="${value}" ${method === value ? 'selected' : ''}>${value || 'All kinds'}</option>`)
                        .join('')}
                </select>
                <input class="dbb-input" type="search" placeholder="IP" value="${escape(ip)}" data-history="ip" data-focus-key="menu-ip" aria-label="Filter by IP">
                <button class="dbb-action is-small" data-action="history-here" aria-pressed="${here}">This page</button>
                <div class="dbb-spacer"></div>
                ${error === 'forbidden' ? '' : `<button class="dbb-action is-small ${confirmClear ? 'is-danger' : ''}" data-action="history-clear">${confirmClear ? 'Click to confirm' : 'Clear'}</button>`}
            </div>
            <div class="dbb-menu-list" id="dbb-request-list" role="listbox" aria-label="History">
                ${list}
                ${more && !error ? `<button class="dbb-action dbb-more-history" data-action="history-more">${loading ? 'Loading…' : 'Load more'}</button>` : ''}
            </div>
        </div>`;
    }

    function xsrfToken() {
        const cookie = document.cookie.split('; ').find((part) => part.startsWith('XSRF-TOKEN='));
        return cookie ? decodeURIComponent(cookie.slice('XSRF-TOKEN='.length)) : '';
    }

    async function clearHistory() {
        if (!state.history.confirmClear) {
            state.history.confirmClear = true;
            render();
            setTimeout(() => {
                if (!state.history.confirmClear) return;
                state.history.confirmClear = false;
                render();
            }, 3000);
            return;
        }
        state.history.confirmClear = false;
        const response = await originalFetch(endpoint.replace(/\/$/, ''), {
            method: 'DELETE',
            headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
        }).catch(() => null);
        if (response?.status === 403) state.history.error = 'forbidden';
        if (response?.ok) {
            for (const id of state.order) if (id !== state.selected) state.records.delete(id);
            state.order = state.order.filter((id) => id === state.selected);
            state.history.items = [];
            state.history.more = false;
        }
        render();
    }

    function openMenu() {
        state.menu = true;
        state.menuQuery = '';
        state.active = state.selected;
        fetchHistory(false);
    }

    function closeMenu(focusTrigger) {
        state.menu = false;
        render();
        if (focusTrigger) root.querySelector('.dbb-picker-trigger')?.focus();
    }

    function choose(id) {
        if (id === null || id === undefined) return;
        closeMenu(true);
        if (!state.records.has(id)) return track(id, true);
        state.selected = id;
        render();
    }

    function moveActive(step) {
        if (!menuIds().length) return;
        const ids = menuIds();
        const index = ids.indexOf(state.active);
        state.active = step === 'first' ? ids[0] : step === 'last' ? ids.at(-1) : ids[Math.min(Math.max(index + step, 0), ids.length - 1)];
        render();
    }

    function placeMenu() {
        const menu = root.querySelector('.dbb-menu');
        const trigger = root.querySelector('.dbb-picker-trigger');
        if (!menu || !trigger) return;
        const box = trigger.getBoundingClientRect();
        const above = box.top - 16;
        const below = window.innerHeight - box.bottom - 16;
        const prefersBelow = state.dock !== 'bottom';
        const placeBelow = prefersBelow ? below >= 220 || below >= above : above < 220 && below > above;
        menu.classList.toggle('is-below', placeBelow);
        menu.classList.toggle('is-above', !placeBelow);
        menu.style.maxHeight = `${Math.max(placeBelow ? below : above, 120)}px`;
    }

    function focusMenu() {
        const search = root.querySelector('.dbb-menu-search');
        if (!search) return;
        search.focus({ preventScroll: true });
        search.setSelectionRange(search.value.length, search.value.length);
        root.querySelector('.dbb-option.is-active')?.scrollIntoView({ block: 'nearest' });
    }

    function settings() {
        const fallback = boot.editor in editors ? boot.editor : 'vscode';
        return `<div class="dbb-settings">
            <label class="dbb-field">
                <span>Editor</span>
                <select class="dbb-select" data-setting="editor">
                    <option value="" ${state.editor ? '' : 'selected'}>App default (${escape(editors[fallback])})</option>
                    ${Object.entries(editors)
                        .map(([key, name]) => `<option value="${key}" ${state.editor === key ? 'selected' : ''}>${escape(name)}</option>`)
                        .join('')}
                </select>
            </label>
            <div class="dbb-field">
                <span>Position</span>
                ${group('Position', docks, state.dock, 'dock', (dock) => `${icons[`dock-${dock}`]}<span>${dock}</span>`).replace('dbb-group', 'dbb-group is-labelled')}
            </div>
            <div class="dbb-field">
                <span>Theme</span>
                ${group('Theme', themes, state.theme, 'theme', (theme) => `${icons[theme]}<span>${theme}</span>`).replace('dbb-group', 'dbb-group is-labelled')}
            </div>
            ${toggle('hideEmpty', 'Hide empty tabs')}
            ${toggle('fullscreen', 'Open in full screen')}
            ${toggle('autoShow', 'Show new requests automatically', 'Switch to each new page, fetch or XHR request as it arrives.')}
            ${toggle('poll', 'Poll for new requests', 'Check the server every 2 seconds for requests from other tabs or tools.')}
            <div class="dbb-settings-footer">
                <span class="dbb-note">Saved in this browser only.</span>
                <button class="dbb-action" data-action="reset">Reset to defaults</button>
            </div>
        </div>`;
    }

    function toggle(key, label, hint = '') {
        return `<label class="dbb-field">
            <span>${label}${hint ? `<span class="dbb-hint">${hint}</span>` : ''}</span>
            <input type="checkbox" class="dbb-check" data-setting="${key}" ${state[key] ? 'checked' : ''}>
        </label>`;
    }

    function panel(record, tab) {
        if (tab === 'views') return viewsPanel(activity(record, 'views'));
        if (activityTabs[tab]) return activityPanel(activity(record, tab));
        if (tab.startsWith('custom:')) return customPanel(record.custom?.find((collector) => `custom:${collector.name}` === tab));
        switch (tab) {
            case 'exceptions':
                return exceptions(activity(record, 'exceptions'));
            case 'inertia':
                return `${record.inertia_page_file ? `<p class="dbb-note">Page: ${source(record.inertia_page_file)}</p>` : ''}<div class="dbb-json">${json(record.inertia_props, 'props', 'props')}</div>`;
            case 'session':
                return `<div class="dbb-json">${json(record.session, 'session', 'session')}</div>`;
            case 'logs':
                return logsPanel();
            case 'config':
                return `<pre class="dbb-block">${escape(state.config?.lines.join('\n') ?? '')}</pre>`;
            case 'queries':
                return queries(record);
            case 'messages':
                return messages(record);
            case 'timeline':
                return timeline(record);
            case 'ai':
                return aiPanel(record);
            default:
                return request(record);
        }
    }

    const keyValues = (rows) =>
        `<table class="dbb-table">${rows.map(([key, value]) => `<tr><th>${escape(key)}</th><td>${value}</td></tr>`).join('')}</table>`;

    const headers = (title, pairs) =>
        pairs?.length
            ? `<h3 class="dbb-heading">${title}</h3>${keyValues(
                  pairs.map(([name, value]) => [name, `<code class="${value === '••••••' ? 'dbb-masked' : ''}">${escape(value)}</code>`]),
              )}`
            : '';

    function missingText(stored) {
        if (stored?.missing === 403) return 'History is not available from this address.';
        if (stored?.missing) return 'This request is no longer stored.';
        return 'Loading…';
    }

    const kindLabels = { request: 'HTTP request', command: 'Console command', job: 'Queued job' };

    function request(record) {
        const queryTime = record.queries.reduce((sum, query) => sum + query.duration_ms, 0);
        const http = isRequest(record);
        const rows = [
            ['ID', `<span class="dbb-mono">#${state.selected}</span> <button class="dbb-action is-small" data-action="copy-id">Copy</button>`],
            ['Kind', escape(kindLabels[record.kind] ?? record.kind ?? kindLabels.request)],
            [http ? 'Method' : 'Type', escape(record.method)],
            [http ? 'URI' : record.kind === 'job' ? 'Job' : 'Command', escape(record.uri)],
            ...(http ? [['Route', record.route ? `<code>${escape(record.route)}</code>` : '-']] : []),
            ...(record.route_name ? [['Route name', `<code>${escape(record.route_name)}</code>`]] : []),
            ...(record.handler ? [['Handler', `<code>${escape(record.handler)}</code>${record.handler_location ? ` <span class="dbb-sub">${source(record.handler_location)}</span>` : ''}`]] : []),
            [http ? 'Status' : 'Exit code', `<span class="dbb-status ${statusOf(record)}">${record.status}</span>`],
            ['Started', record.time_ms ? `${escape(new Date(record.time_ms).toLocaleString())}` : '-'],
            ['Duration', ms(record.duration_ms)],
            ...(record.memory_peak_bytes ? [['Peak memory', megabytes(record.memory_peak_bytes)]] : []),
            ...(record.user ? [['Auth', record.user.guest ? 'Guest' : `<span class="dbb-mono">${escape(record.user.column ?? 'id')} = ${escape(record.user.id)}</span>`]] : []),
            ...(http ? [['IP', record.ip ? `<span class="dbb-mono">${escape(record.ip)}</span>` : '-']] : []),
            ...(http ? [['Inertia component', escape(record.inertia_component ?? '-')]] : []),
            ['Queries', `${record.queries.length} in ${ms(queryTime)}`],
        ];
        const details = record.details?.length
            ? `<h3 class="dbb-heading">Details</h3>${keyValues(record.details.map(([name, value]) => [name, `<code>${escape(value)}</code>`]))}`
            : '';
        const env = record.environment;
        const laravel = env
            ? `<h3 class="dbb-heading">Laravel</h3>${keyValues([
                  ['Version', escape(env.laravel_version ?? '-')],
                  ['App', escape(env.app_name ?? '-')],
                  ['Environment', escape(env.environment ?? '-')],
                  ['Debug', env.debug ? 'on' : 'off'],
                  ['URL', escape(env.url ?? '-')],
              ])}`
            : '';
        const body =
            record.request_body !== null && record.request_body !== undefined
                ? `<h3 class="dbb-heading">Body</h3><div class="dbb-json">${json(record.request_body, 'body', 'body')}</div>`
                : '';
        return `${keyValues(rows)}${details}${body}${headers('Request headers', record.request_headers)}${headers('Response headers', record.response_headers)}${headers('Cookies', record.cookies)}${laravel}`;
    }

    const sqlKeywords =
        'select|from|where|and|or|not|in|is|null|insert|into|values|update|set|delete|join|left|right|inner|outer|full|cross|on|as|order|by|group|having|limit|offset|returning|conflict|do|nothing|distinct|case|when|then|else|end|asc|desc|union|all|exists|like|ilike|between|true|false|count|sum|avg|min|max|with|default|excluded|create|table|index|drop|alter|primary|key|references|using|lateral|filter|over|partition|coalesce|cast|interval';
    const sqlTokens = new RegExp(
        `(--[^\\n]*|/\\*[\\s\\S]*?(?:\\*/|$))|('(?:[^']|'')*'?)|("(?:[^"]|"")*"?|\`[^\`]*\`?)|(\\$\\d+|\\?)|(\\b\\d+(?:\\.\\d+)?\\b)|(\\b(?:${sqlKeywords})\\b)`,
        'gi',
    );
    const goKeywords =
        'break|case|chan|const|continue|default|defer|else|fallthrough|for|func|go|goto|if|import|interface|map|package|range|return|select|struct|switch|type|var|true|false|nil|iota';
    const goTokens = new RegExp(
        [
            '(//[^\\n]*|/\\*[\\s\\S]*?(?:\\*/|$))',
            '(`[^`]*`?|"(?:[^"\\\\\\n]|\\\\.)*"?|\'(?:[^\'\\\\\\n]|\\\\[^\\n]{1,9}?)\')',
            '(\\b0[xX][0-9a-fA-F_]+\\b|\\b\\d[\\d_]*(?:\\.\\d[\\d_]*)?(?:[eE][+-]?\\d+)?i?\\b)',
            `(\\b(?:${goKeywords})\\b)`,
        ].join('|'),
        'g',
    );

    function tokens(text, pattern, kinds) {
        const pieces = [];
        let last = 0;
        for (const match of text.matchAll(pattern)) {
            if (!match[0]) continue;
            if (match.index > last) pieces.push(['', text.slice(last, match.index)]);
            pieces.push([kinds[match.slice(1).findIndex((group) => group !== undefined)], match[0]]);
            last = match.index + match[0].length;
        }
        if (last < text.length) pieces.push(['', text.slice(last)]);
        return pieces;
    }

    function paint(pieces) {
        return pieces.map(([kind, text]) => (kind ? `<span class="dbb-syn-${kind}">${escape(text)}</span>` : escape(text))).join('');
    }

    function highlightSql(sql) {
        return paint(tokens(sql, sqlTokens, ['comment', 'string', 'ident', 'param', 'number', 'keyword']));
    }

    function highlightGoLines(lines) {
        const result = [[]];
        for (const [kind, text] of tokens(lines.join('\n'), goTokens, ['comment', 'string', 'number', 'keyword'])) {
            text.split('\n').forEach((part, index) => {
                if (index) result.push([]);
                if (part) result[result.length - 1].push([kind, part]);
            });
        }
        return result.map(paint);
    }

    function highlightPlan(line) {
        const label = line.match(/^(\s*)([A-Z][A-Za-z ]*:)(\s.*)$/);
        if (label) return `${escape(label[1])}<span class="dbb-syn-meta">${escape(label[2])}</span>${highlightSql(label[3])}`;
        const node = line.match(/^(\s*(?:->\s*)?)(.*?)(\s*\((?:cost|actual)=.*)?$/);
        return `${escape(node[1])}<span class="dbb-syn-node">${escape(node[2])}</span>${node[3] ? `<span class="dbb-syn-comment">${escape(node[3])}</span>` : ''}`;
    }

    function formatSql(sql) {
        return sql
            .split(/('(?:[^']|'')*'|"(?:[^"]|"")*")/)
            .map((part, index) =>
                index % 2
                    ? part
                    : part
                          .replace(
                              /\s+(from|where|order by|group by|having|limit|offset|values|returning|on conflict|set|union(?: all)?|(?:inner |left |right |full |cross )?join)\b/gi,
                              '\n$1',
                          )
                          .replace(/\s+(and|or)\s+/gi, '\n  $1 '),
            )
            .join('');
    }

    function queries(record) {
        if (!record.queries.length) return `<p class="dbb-empty">No queries.${record.queries_excluded ? ` ${record.queries_excluded} excluded.` : ''}</p>`;
        const total = record.queries.reduce((sum, query) => sum + query.duration_ms, 0);
        const duplicates = record.queries.filter((query) => query.duplicate).length;
        const connections = [...new Set(record.queries.map((query) => query.connection))];
        const longest = Math.max(...record.queries.map((query) => query.duration_ms), 0.001);
        let rows = record.queries.map((query, index) => ({ query, index }));
        if (state.onlyDuplicates) rows = rows.filter(({ query }) => query.duplicate);
        if (connections.includes(state.connection)) rows = rows.filter(({ query }) => query.connection === state.connection);
        if (state.sortQueries === 'duration') rows.sort((a, b) => b.query.duration_ms - a.query.duration_ms);
        return `
            <div class="dbb-toolbar">
                <span class="dbb-note">${record.queries.length} ${record.queries.length === 1 ? 'query' : 'queries'} in ${ms(total)}${duplicates ? ` · ${duplicates} duplicates` : ''}${record.queries_excluded ? ` · ${record.queries_excluded} excluded` : ''}</span>
                <div class="dbb-spacer"></div>
                ${
                    connections.length > 1
                        ? `<select class="dbb-select" data-filter="connection" aria-label="Connection">
                            <option value="">All connections</option>
                            ${connections.map((name) => `<option value="${escape(name)}" ${state.connection === name ? 'selected' : ''}>${escape(name)}</option>`).join('')}
                        </select>`
                        : ''
                }
                ${duplicates ? `<button class="dbb-action" data-action="duplicates" aria-pressed="${state.onlyDuplicates}">Duplicates only</button>` : ''}
                <button class="dbb-action" data-action="format" aria-pressed="${state.formatSql}">Format SQL</button>
                ${group('Order', ['time', 'duration'], state.sortQueries, 'sort', (order) => `<span>${order === 'time' ? 'In order' : 'Slowest'}</span>`).replace('dbb-group', 'dbb-group is-labelled')}
            </div>
            ${rows.length ? '' : '<p class="dbb-empty">No queries match.</p>'}
            <div class="dbb-queries"><table class="dbb-table">
                ${rows
                    .map(({ query, index }) => {
                        const explain = state.explains.get(`${state.selected}:${index}`);
                        return `<tr class="dbb-query ${query.slow ? 'is-slow' : ''}">
                            <td class="dbb-time">
                                ${ms(query.duration_ms)}
                                <span class="dbb-duration" style="--dbb-share:${((query.duration_ms / longest) * 100).toFixed(1)}%" aria-hidden="true"></span>
                            </td>
                            <td class="dbb-query-sql">
                                <code class="dbb-sql">${highlightSql(state.formatSql ? formatSql(query.sql) : query.sql)}</code>
                                ${query.bindings.length ? `<div class="dbb-sub">bindings: ${escape(query.bindings.join(', '))}</div>` : ''}
                                <div class="dbb-sub">${escape(query.connection)} · ${source(query.origin ?? query.location)}
                                    ${query.origin && query.origin !== query.location ? `<span class="dbb-dim">built at ${source(query.location)}</span>` : ''}
                                    ${query.duplicate ? '<span class="dbb-flag">duplicate</span>' : ''}
                                    ${query.bindings_hidden ? '<span class="dbb-flag is-muted" title="Laravel hid at least one bound value">values hidden</span>' : ''}
                                    ${query.slow ? '<span class="dbb-flag is-error">slow</span>' : ''}
                                </div>
                                ${query.backtrace?.length > 1 ? `<details class="dbb-trace"><summary>Call stack (${query.backtrace.length})</summary><ol>${query.backtrace.map((frame) => `<li>${source(frame)}</li>`).join('')}</ol></details>` : ''}
                                ${explain ? plan(explain, query) : ''}
                                ${state.results.has(`${state.selected}:${index}`) ? resultTable(state.results.get(`${state.selected}:${index}`)) : ''}
                            </td>
                            <td class="dbb-actions">
                                <button class="dbb-action" data-action="copy" data-index="${index}">Copy</button>
                                ${query.explainable && boot.features?.explain !== false ? `<button class="dbb-action" data-action="explain" data-index="${index}" aria-pressed="${Boolean(explain)}">Explain</button>` : ''}
                                ${query.runnable && boot.features?.query_result !== false ? `<button class="dbb-action" data-action="run" data-index="${index}" aria-pressed="${state.results.has(`${state.selected}:${index}`)}">Run</button>` : ''}
                            </td>
                        </tr>`;
                    })
                    .join('')}
            </table></div>`;
    }

    function plan(explain, query) {
        if (explain.loading) return '<div class="dbb-plan is-loading">Explaining…</div>';
        if (explain.error) return `<div class="dbb-plan is-error">${escape(explain.error)}</div>`;
        return `<div class="dbb-plan-box">
            <pre class="dbb-plan">${explain.plan.map(highlightPlan).join('\n')}</pre>
            <form class="dbb-visual" method="post" action="https://explain.dalibo.com/new" target="_blank">
                <input type="hidden" name="title" value="${escape(`${location.pathname} #${state.selected}`)}">
                <input type="hidden" name="plan" value="${escape(explain.plan.join('\n'))}">
                <input type="hidden" name="query" value="${escape(query.sql)}">
                <button type="submit" class="dbb-action is-small" title="Sends this plan and SQL to explain.dalibo.com">Visual explain ↗</button>
            </form>
        </div>`;
    }

    function resultTable(result) {
        if (result.loading) return '<div class="dbb-plan is-loading">Running…</div>';
        if (result.error) return `<div class="dbb-plan is-error">${escape(result.error)}</div>`;
        if (!result.rows.length) return '<div class="dbb-plan">No rows.</div>';
        const cell = (value) => (value === null ? '<span class="dbb-json-null">null</span>' : escape(typeof value === 'object' ? JSON.stringify(value) : value));
        return `<div class="dbb-result">
            <table class="dbb-table">
                <tr>${result.columns.map((column) => `<th>${escape(column)}</th>`).join('')}</tr>
                ${result.rows.map((row) => `<tr>${row.map((value) => `<td>${cell(value)}</td>`).join('')}</tr>`).join('')}
            </table>
            <p class="dbb-note">${result.rows.length} row${result.rows.length === 1 ? '' : 's'}${result.rows.length === 100 ? ', first 100 only' : ''}</p>
        </div>`;
    }

    async function runQuery(index) {
        const key = `${state.selected}:${index}`;
        if (state.results.has(key) && !state.results.get(key).loading) {
            state.results.delete(key);
            return render();
        }
        state.results.set(key, { loading: true });
        render();
        const response = await originalFetch(`${endpoint}${state.selected}/queries/${index}/result`, { headers: { Accept: 'application/json' } }).catch(() => null);
        const data = response ? await response.json().catch(() => ({})) : {};
        state.results.set(
            key,
            response?.ok ? { columns: data.columns ?? [], rows: data.rows ?? [] } : { error: data.message ?? `The query could not run (${response?.status ?? 'network error'}).` },
        );
        render();
    }

    async function runExplain(index) {
        const key = `${state.selected}:${index}`;
        if (state.explains.has(key) && !state.explains.get(key).loading) {
            state.explains.delete(key);
            return render();
        }
        state.explains.set(key, { loading: true });
        render();
        const response = await originalFetch(`${endpoint}${state.selected}/queries/${index}/explain`, {
            headers: { Accept: 'application/json' },
        });
        const data = await response.json().catch(() => ({}));
        state.explains.set(key, response.ok ? { plan: data.plan ?? [] } : { error: data.message ?? `Explain failed (${response.status}).` });
        render();
    }

    const fields = (pairs) => pairs.map(([key, value]) => `${escape(key)}=${escape(value)}`).join(' · ');

    function messages(record) {
        if (!record.messages.length) return '<p class="dbb-empty">No messages.</p>';
        return `<div class="dbb-toolbar">
                <input class="dbb-input" type="search" placeholder="Search messages" value="${escape(state.filter.q)}" data-filter="q" data-focus-key="messages-q" aria-label="Search messages">
                <select class="dbb-select" data-filter="level" aria-label="Level">
                    <option value="">All levels</option>
                    ${levels.map((level) => `<option value="${level}" ${state.filter.level === level ? 'selected' : ''}>${level}</option>`).join('')}
                </select>
            </div>
            <div data-messages>${messageRows(record)}</div>`;
    }

    function messageRows(record) {
        const q = state.filter.q.trim().toLowerCase();
        const rows = record.messages
            .map((message, index) => ({ message, key: `${state.selected}:${index}` }))
            .filter(
                ({ message }) =>
                    (!state.filter.level || message.level.toUpperCase() === state.filter.level) &&
                    (!q || [message.message, message.target, ...message.fields.flat()].join(' ').toLowerCase().includes(q)),
            );
        if (!rows.length) return '<p class="dbb-empty">No messages match.</p>';
        return `<table class="dbb-table">${rows
            .map(({ message, key }) => {
                const long = message.message.length > 160 || message.message.includes('\n');
                const open = state.longMessages.has(key);
                return `<tr>
                    <td class="dbb-time">${ms(message.at_ms)}</td>
                    <td class="dbb-level-cell"><span class="dbb-level is-${escape(message.level.toLowerCase())}">${escape(message.level)}</span></td>
                    <td>
                        ${message.message ? `<div class="dbb-message ${long && !open ? 'is-clamped' : ''}">${escape(message.message)}</div>` : ''}
                        ${long ? `<button class="dbb-more" data-action="more" data-key="${key}" aria-expanded="${open}">${open ? 'Show less' : 'Show more'}</button>` : ''}
                        ${message.value !== null && message.value !== undefined ? `<div class="dbb-json">${json(message.value, message.target === 'dump' ? 'dump' : 'value', `dump-${key}`)}</div>` : ''}
                        <div class="dbb-sub">${[escape(message.target), fields(message.fields), message.location ? source(message.location) : ''].filter(Boolean).join(' · ')}</div>
                    </td>
                </tr>`;
            })
            .join('')}</table>`;
    }

    function toggleMessage(button) {
        const key = button.dataset.key;
        const open = !state.longMessages.has(key);
        if (open) state.longMessages.add(key);
        else state.longMessages.delete(key);
        button.previousElementSibling.classList.toggle('is-clamped', !open);
        button.setAttribute('aria-expanded', open);
        button.textContent = open ? 'Show less' : 'Show more';
    }

    function exceptions(entries) {
        const groups = new Map();
        for (const entry of entries) {
            const location = entry.fields.find(([key]) => key === 'location')?.[1] ?? '';
            const key = `${entry.message}\u0000${location}`;
            if (groups.has(key)) groups.get(key).count += 1;
            else groups.set(key, { entry, count: 1 });
        }
        return [...groups.values()]
            .map(({ entry, count }) => {
                const field = (name) => entry.fields.find(([key]) => key === name)?.[1];
                let causes = [];
                try {
                    causes = JSON.parse(field('causes') ?? '[]');
                } catch {
                    causes = [];
                }
                return `<div class="dbb-exception">
                    <div class="dbb-exception-type">
                        <span>${escape(field('type') ?? 'Error')}${count > 1 ? ` <span class="dbb-pill is-error" title="Occurrences">×${count}</span>` : ''}</span>
                        <span class="dbb-time">${ms(entry.at_ms)}</span>
                    </div>
                    <div class="dbb-exception-message">${escape(entry.message)}</div>
                    ${field('location') ? `<div class="dbb-sub">${source(field('location'))}</div>` : ''}
                    ${entry.code ? codeSnippet(entry.code, groups.size === 1) : ''}
                    ${causes.length ? `<ol class="dbb-causes">${causes.map((cause) => `<li>${escape(cause)}</li>`).join('')}</ol>` : ''}
                </div>`;
            })
            .join('');
    }

    function codeSnippet(code, open) {
        const width = String(code.start_line + code.lines.length - 1).length;
        const painted = highlightGoLines(code.lines);
        return `<details class="dbb-code" ${open ? 'open' : ''}>
            <summary>Code</summary>
            <pre>${code.lines
                .map((_, index) => {
                    const number = code.start_line + index;
                    return `<span class="${number === code.line ? 'is-line' : ''}"><span class="dbb-code-number">${String(number).padStart(width)}</span>${painted[index]}</span>`;
                })
                .join('\n')}</pre>
        </details>`;
    }

    function customPanel(collector) {
        if (!collector?.entries.length) return '<p class="dbb-empty">No entries.</p>';
        return `<div class="dbb-json">${collector.entries.map((entry, index) => json(entry, index, `custom-${collector.name}-${index}`)).join('')}</div>`;
    }

    function logsPanel() {
        if (!state.logs) return '<p class="dbb-empty">Loading…</p>';
        return `<div class="dbb-toolbar">
                <span class="dbb-note">${escape(state.logs.file)} · last ${state.logs.lines.length} lines</span>
                <div class="dbb-spacer"></div>
                <button class="dbb-action is-small" data-action="logs-refresh">Refresh</button>
            </div>
            <pre class="dbb-block">${state.logs.lines.map((line) => `<span class="${/\b(ERROR|CRITICAL|ALERT|EMERGENCY)\b/.test(line) ? 'is-error' : /\bWARN(ING)?\b/.test(line) ? 'is-warning' : ''}">${escape(line)}</span>`).join('\n')}</pre>`;
    }

    const unavailableKey = 'laravel-debugbar-unavailable';

    async function loadExtra(name) {
        if (boot.features && boot.features[name] === false) return;
        const unavailable = new Set(JSON.parse(sessionStorage.getItem(unavailableKey) || '[]'));
        if (!boot.features && unavailable.has(name)) return;
        const response = await originalFetch(`${prefix}/${name}`, { headers: { Accept: 'application/json' } }).catch(() => null);
        if (response?.status === 403 || response?.status === 404) {
            unavailable.add(name);
            sessionStorage.setItem(unavailableKey, JSON.stringify([...unavailable]));
        }
        state[name] = response?.ok ? await response.json() : null;
        render();
    }

    function viewsPanel(entries) {
        const groups = new Map();
        for (const entry of entries) {
            const name = entry.fields.find(([key]) => key === 'view')?.[1] ?? entry.message;
            const file = entry.fields.find(([key]) => key === 'file')?.[1];
            const key = `${name} ${file}`;
            const group = groups.get(key) ?? { name, count: 0, total: 0, timed: false, first: entry.at_ms, file };
            group.count += 1;
            group.params = entry.fields.find(([key]) => key === 'params')?.[1] ?? group.params;
            group.data = entry.value ?? group.data;
            group.total += entry.duration_ms ?? 0;
            group.timed ||= entry.duration_ms != null;
            groups.set(key, group);
        }
        return `<table class="dbb-table">${[...groups.values()]
            .map(
                (group) => `<tr>
                    <td class="dbb-time">${ms(group.first)}</td>
                    <td><span class="dbb-mono">${escape(group.name)}</span>${group.file ? ` <span class="dbb-sub">${source(group.file)}</span>` : ''}${group.count > 1 ? ` <span class="dbb-pill" title="Rendered ${group.count} times">×${group.count}</span>` : ''}${group.params !== undefined ? ` <span class="dbb-pill" title="Parameters passed to the view">${escape(group.params)} ${group.params === '1' ? 'param' : 'params'}</span>` : ''}${group.data !== null && group.data !== undefined ? `<div class="dbb-json">${json(group.data, 'data', `view-${escape(group.name)}`)}</div>` : ''}</td>
                    <td class="dbb-time">${group.timed ? ms(group.total) : ''}</td>
                </tr>`,
            )
            .join('')}</table>`;
    }

    function json(value, key, path) {
        const label = `<span class="dbb-json-key">${escape(key)}</span>`;
        if (value !== null && typeof value === 'object') {
            const entries = Array.isArray(value) ? value.map((item, index) => [index, item]) : Object.entries(value);
            const size = Array.isArray(value) ? `[${entries.length}]` : `{${entries.length}}`;
            if (!entries.length) return `<div class="dbb-json-leaf">${label}<span class="dbb-json-meta">${Array.isArray(value) ? '[]' : '{}'}</span></div>`;
            const open = path.includes('.') ? state.expanded.has(path) : !state.collapsed.has(path);
            return `<details data-path="${escape(path)}" ${open ? 'open' : ''}>
                <summary>${label}<span class="dbb-json-meta">${size}</span></summary>
                <div class="dbb-json-children">${entries.map(([child, item]) => json(item, child, `${path}.${child}`)).join('')}</div>
            </details>`;
        }
        const type = value === null ? 'null' : typeof value;
        const text = type === 'string' ? `"${value}"` : String(value);
        return `<div class="dbb-json-leaf">${label}<span class="dbb-json-${type}">${escape(text)}</span></div>`;
    }

    function forgetButton(entry) {
        if (entry.kind !== 'cache' || !/hit|written/i.test(entry.message)) return '';
        const field = (name) => entry.fields.find(([key]) => key === name)?.[1];
        const key = field('key');
        if (!key) return '';
        const store = field('store') ?? '';
        const result = state.forgotten.get(`${store}\u0000${key}`);
        if (result !== undefined) return `<span class="dbb-note">${result === true ? 'Forgotten' : result === false ? 'Not in cache' : escape(result)}</span>`;
        return `<button class="dbb-action is-small" data-action="forget" data-store="${escape(store)}" data-key="${escape(key)}">Forget</button>`;
    }

    async function forget(button) {
        const { store, key } = button.dataset;
        const params = new URLSearchParams({ key });
        if (store) params.set('store', store);
        const response = await originalFetch(`${prefix}/cache?${params}`, {
            method: 'DELETE',
            headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
        }).catch(() => null);
        const data = response?.ok ? await response.json().catch(() => ({})) : null;
        state.forgotten.set(`${store}\u0000${key}`, data ? data.forgotten === true : response?.status === 403 ? 'Not allowed' : 'Failed');
        render();
    }

    function activityPanel(entries) {
        return `<table class="dbb-table">${entries
            .map(
                (entry) => `<tr>
                    <td class="dbb-time">${ms(entry.at_ms)}</td>
                    <td>
                        ${escape(entry.message)}
                        ${entry.fields.length ? `<div class="dbb-sub">${fields(entry.fields)}</div>` : ''}
                    </td>
                    <td class="dbb-actions">${forgetButton(entry)}</td>
                    <td class="dbb-time">${entry.duration_ms == null ? '' : ms(entry.duration_ms)}</td>
                </tr>`,
            )
            .join('')}</table>`;
    }

    const timelineKinds = { middleware: 'Middleware', handler: 'Handler', measure: 'Measure', query: 'Query', cache: 'Cache', http: 'HTTP', view: 'View', mail: 'Mail', notification: 'Notification', broadcast: 'Broadcast', agent: 'Agent', model: 'Model', tool: 'Tool' };
    const activityKind = { cache: 'cache', redis: 'cache', http: 'http', views: 'view', mail: 'mail', notification: 'notification', broadcast: 'broadcast' };
    const driverFields = { cache: 'store', mail: 'mailer', notification: 'sender' };

    const isTimed = (entry) => entry.kind !== 'mail' || entry.message.toLowerCase() === 'mail sent';

    function activityItem(entry) {
        const field = (name) => entry.fields?.find(([key]) => key === name)?.[1];
        const concept = { mail: 'Mail', notification: 'Notification', broadcast: 'Broadcast' }[entry.kind];
        const message = entry.kind === 'http' ? entry.message.replace(/\s+\d+(?:\.\d+)?(?:µs|ms|s)$/, '') : entry.message;
        const [label, detail] = {
            cache: () => ['Cache', from(entry.kind === 'cache' ? entry.message.replace(/^cache\s+/i, '') : entry.message, field('store'))],
            http: () => ['HTTP', message.replace(/^http\s+/i, '')],
            views: () => ['View', field('view') ?? message],
        }[entry.kind]?.() ?? [concept ?? message, ''];
        const driver = {
            mail: () => field('mailer'),
            notification: () => (entry.message.startsWith('Slack') ? 'slack' : ['sms', field('sender')].filter(Boolean).join(' · ')),
            broadcast: () => 'log',
        }[entry.kind]?.();
        return {
            label,
            detail,
            driver,
            dot: entry.duration_ms == null,
            start_ms: Math.max(entry.at_ms - (entry.duration_ms ?? 0), 0),
            duration_ms: entry.duration_ms ?? 0,
            kind: activityKind[entry.kind],
            params: (entry.fields ?? [])
                .filter(([key]) => key !== 'location' && key !== driverFields[entry.kind])
                .map(([key, value]) => [key, key === 'payload' && value.length > 200 ? `${value.slice(0, 200)}…` : value]),
            location: field('location'),
        };
    }

    const aiKind = (span) => (span.kind === 'agent' || span.kind === 'tool' ? span.kind : 'model');
    const aiMedia = (span) => !['agent', 'model', 'tool'].includes(span.kind);
    const tokenCount = (value) => (value >= 1e6 ? `${(value / 1e6).toFixed(1)}M` : value >= 1000 ? `${(value / 1000).toFixed(1)}K` : String(value));
    const totalTokens = (usage) => (usage ? usage.input_tokens + usage.output_tokens : 0);
    const from = (...names) => names.filter(Boolean).join(' · ');

    function aiUsage(spans, index) {
        const span = spans[index];
        if (span.usage || span.kind !== 'agent') return span.usage;
        const calls = spans.filter((child) => child.parent === index && child.kind === 'model' && child.usage);
        if (!calls.length) return null;
        const sum = (key) => calls.reduce((total, call) => total + call.usage[key], 0);
        return { input_tokens: sum('input_tokens'), output_tokens: sum('output_tokens'), cached_tokens: sum('cached_tokens'), reasoning_tokens: sum('reasoning_tokens') };
    }

    function aiFinish(spans, index) {
        const span = spans[index];
        if (span.finish_reason !== 'model') return span.finish_reason;
        const calls = spans.filter((call) => call.parent === index && call.kind === 'model' && call.finish_reason);
        return calls.sort((a, b) => a.start_ms - b.start_ms).at(-1)?.finish_reason ?? span.finish_reason;
    }

    function aiParams(span, usage, finish) {
        return [
            ['Provider', span.provider],
            ['Model', span.model],
            ['Input tokens', usage?.input_tokens],
            ['Output tokens', usage?.output_tokens],
            ['Cached tokens', usage?.cached_tokens || null],
            ['Reasoning tokens', usage?.reasoning_tokens || null],
            ['Finish reason', finish],
            ['Failover', (span.failovers ?? []).join('; ')],
            ['Waiting for approval', (span.approvals ?? []).join(', ')],
            ['Error', span.error],
        ].filter(([, value]) => value !== null && value !== undefined && value !== '');
    }

    function aiItems(record) {
        const spans = record.ai ?? [];
        const items = spans.map((span, index) => {
            const usage = aiUsage(spans, index);
            return {
                label: span.name,
                driver: span.kind === 'tool' ? '' : span.kind === 'model' ? span.provider : from(span.provider, span.model),
                dot: span.duration_ms == null,
                start_ms: span.start_ms,
                duration_ms: span.duration_ms ?? 0,
                kind: aiKind(span),
                tokens: span.kind === 'tool' ? 0 : totalTokens(usage),
                error: span.error,
                ai: span.kind,
                media: aiMedia(span),
                params: aiParams(span, usage, aiFinish(spans, index)),
            };
        });
        spans.forEach((span, index) => {
            if (items[span.parent]) items[index].within = items[span.parent];
        });
        return items;
    }

    function contains(outer, inner) {
        return !outer.dot && inner.start_ms + 0.001 >= outer.start_ms && inner.start_ms + inner.duration_ms <= outer.start_ms + outer.duration_ms + 0.001;
    }

    function containerOf(item, earlier) {
        const run = item.ai && !item.media;
        return earlier
            .filter((other) => !(run && other.ai) && contains(other, item))
            .reduce((shortest, other) => (!shortest || other.duration_ms <= shortest.duration_ms ? other : shortest), undefined);
    }

    function timelineItems(record) {
        const items = [
            ...(record.phases ?? []).map((phase) => ({
                label: phase.kind === 'handler' ? 'Handler' : 'Middleware',
                detail: phase.detail,
                start_ms: phase.start_ms,
                duration_ms: phase.duration_ms,
                kind: phase.kind,
                params: [],
                includes: phase.includes ?? [],
            })),
            ...record.measures.map((measure) => ({ label: measure.label, start_ms: measure.start_ms, duration_ms: measure.duration_ms, kind: 'measure', params: measure.params ?? [] })),
            ...(record.activity ?? []).filter((entry) => activityKind[entry.kind] && isTimed(entry)).map(activityItem),
            ...aiItems(record),
            ...(boot.features?.timeline_queries
                ? record.queries.map((query) => ({ label: 'Query', detail: query.sql.replace(/\s+/g, ' ').trim(), start_ms: query.start_ms, duration_ms: query.duration_ms, kind: 'query', params: [], sql: query.sql, location: query.location }))
                : []),
        ].sort((a, b) => a.start_ms - b.start_ms || b.duration_ms - a.duration_ms);
        items.forEach((item, position) => (item.parent = item.within ?? containerOf(item, items.slice(0, position))));
        return items;
    }

    const isPhase = (item) => item.kind === 'middleware' || item.kind === 'handler';

    function repeatedLabels(items, total) {
        const groups = new Map();
        for (const item of items.filter((item) => !item.dot && !isPhase(item))) {
            const label = item.detail ? `${item.label} ${item.detail}` : item.label;
            const group = groups.get(label) ?? { label, kind: item.kind, count: 0, total: 0 };
            group.count += 1;
            group.total += item.duration_ms;
            groups.set(label, group);
        }
        const repeated = [...groups.values()].filter((group) => group.count > 1).sort((a, b) => b.total - a.total);
        if (!repeated.length) return '';
        return `<ul class="dbb-tl-repeats">${repeated
            .map(
                (group) => `<li><i class="dbb-swatch is-${group.kind}"></i><span class="dbb-tl-name" title="${escape(group.label)}">${escape(group.label)}</span>
                    <span class="dbb-tl-ms">${group.count}×, ${ms(group.total)} total, ${percent(group.total, total)}</span></li>`,
            )
            .join('')}</ul>`;
    }

    const percent = (value, total) => `${((value / total) * 100).toFixed(value / total < 0.1 ? 1 : 0)}%`;

    const driverText = (item) => (item.driver ? ` <span class="dbb-tl-driver">${escape(item.driver)}</span>` : '');

    const detailText = (item) => (item.detail ? ` <span class="dbb-tl-detail ${item.kind === 'query' ? 'is-code' : ''}">${escape(item.detail)}</span>` : '');

    function timelineTip(item, self) {
        const rows = [
            ['Start', ms(item.start_ms)],
            ...(item.dot ? [] : [['Duration', ms(item.duration_ms)]]),
            ...(self === null ? [] : [['Self time', ms(self)]]),
            ...(item.includes?.length ? [['Includes middleware', item.includes.map(escape).join(', ')]] : []),
            ...item.params.map(([key, value]) => [key, escape(value)]),
            ...(item.location ? [['Location', escape(item.location)]] : []),
        ];
        return `<strong class="dbb-tip-title">${item.sql ? `<code class="dbb-sql">${highlightSql(item.sql)}</code>` : escape(item.label)}${item.sql ? '' : detailText(item)}${driverText(item)}</strong>
            <dl>${rows.map(([key, value]) => `<dt>${escape(key)}</dt><dd>${value}</dd>`).join('')}</dl>`;
    }

    const kindIcon = (kind, name) =>
        `<span class="dbb-tl-icon is-${kind}" title="${name}">${icons[`kind-${kind}`]}</span><span class="dbb-tl-sr">${name}</span>`;

    function timelineNodes(request, items) {
        const nodes = [request, ...items].map((item, index) => ({ item, index, children: [] }));
        const byItem = new Map(nodes.map((node) => [node.item, node]));
        for (const node of nodes.slice(1)) byItem.get(node.item.parent ?? request).children.push(node);
        return nodes[0];
    }

    function timelineRows(node, total, slowest, guides = [], last = true, depth = 0) {
        const key = `${state.selected}:${node.index}`;
        const open = !state.timelineClosed.has(key);
        const lines = depth ? [...guides, last ? 'is-elbow is-last' : 'is-elbow'] : [];
        const row = timelineRow(node, total, { key, open, lines, slowest: node.item === slowest });
        if (!open) return row;
        const inherited = depth ? [...guides, last ? '' : 'is-line'] : [];
        return row + node.children.map((child, index) => timelineRows(child, total, slowest, inherited, index === node.children.length - 1, depth + 1)).join('');
    }

    function selfTime(item, children) {
        const timed = children.map((child) => child.item).filter((child) => !child.dot);
        if (!timed.length) return null;
        const end = item.start_ms + item.duration_ms;
        const inside = timed.map((child) => {
            const start = Math.max(child.start_ms, item.start_ms);
            return { start_ms: start, duration_ms: Math.max(Math.min(child.start_ms + child.duration_ms, end) - start, 0) };
        });
        return Math.max(item.duration_ms - covered(inside), 0);
    }

    function requestChips(item) {
        if (!item.chips) return '';
        return `<span class="dbb-tl-chip">${escape(item.chips.method)}</span><span class="dbb-status ${statusClass(item.chips.status)}">${item.chips.status}</span>`;
    }

    function timelineRow({ item, index, children }, total, { key, open, lines, slowest }) {
        const start = (item.start_ms / total) * 100;
        const width = (item.duration_ms / total) * 100;
        const spent = selfTime(item, children);
        const self = spent !== null && spent >= 0.005 ? spent : null;
        const toggle = children.length
            ? `<button type="button" class="dbb-tl-toggle" data-action="timeline-toggle" data-key="${key}" data-focus-key="timeline-${index}" aria-expanded="${open}" aria-label="${open ? 'Collapse' : 'Expand'} ${escape(item.label)}">${open ? icons.down : icons.right}</button>`
            : '';
        const iconName = item.kind === 'request' ? item.label : timelineKinds[item.kind];
        return `<div class="dbb-tl-row ${item.error ? 'is-failed' : ''} ${state.timelineRow === key ? 'is-selected' : ''}" tabindex="0" data-tip data-row="${key}" data-focus-key="row-${index}">
            <span class="dbb-tl-label"><span class="dbb-tl-tree">${lines.map((line) => `<span class="dbb-tl-guide ${line}"></span>`).join('')}<span class="dbb-tl-slot ${children.length && open ? 'is-open' : ''}">${toggle}</span></span>${kindIcon(item.kind, iconName)}${requestChips(item)}<span class="dbb-tl-name">${escape(item.label)}</span>${detailText(item)}${driverText(item)}</span>
            <div class="dbb-tl-track">
                ${
                    item.dot
                        ? `<span class="dbb-tl-bar is-${item.kind} is-dot" style="left:clamp(4px, ${start}%, calc(100% - 4px))"></span>`
                        : `<span class="dbb-tl-bar is-${item.kind}" style="left:${start}%;width:max(2px, ${width}%)"></span>
                <span class="dbb-tl-time"><span class="dbb-tl-ms">${ms(item.duration_ms)}${item.tokens ? `<span class="dbb-tl-tok"> · ${tokenCount(item.tokens)} tok</span>` : ''}</span>${self === null ? '' : `<span class="dbb-tl-self">self ${ms(self)}</span>`}${slowest ? '<span class="dbb-tl-slowest" title="Slowest">Slowest</span>' : ''}</span>
                <span class="dbb-tl-edge is-left" hidden>‹ ${ms(item.duration_ms)}</span><span class="dbb-tl-edge is-right" hidden>${ms(item.duration_ms)} ›</span>`
                }
            </div>
            <div class="dbb-tl-percent">${item.dot ? '' : percent(item.duration_ms, total)}</div>
            <div class="dbb-tip-source" hidden>${timelineTip(item, self)}</div>
        </div>`;
    }

    function requestItem(record) {
        const http = isRequest(record);
        const path = (record.uri ?? '').split('?')[0];
        return {
            label: http ? 'Request' : record.kind === 'job' ? 'Job' : 'Command',
            detail: http ? (record.route ?? path) : record.uri,
            start_ms: 0,
            duration_ms: record.duration_ms,
            kind: 'request',
            params: [],
            chips: http && record.method && record.status ? { method: record.method, status: record.status } : null,
        };
    }

    const namesDefault = 'clamp(160px, 40cqw, 292px)';

    function timeline(record) {
        const total = Math.max(record.duration_ms, 0.001);
        const items = timelineItems(record);
        const kinds = Object.keys(timelineKinds).filter((kind) => items.some((item) => item.kind === kind));
        const request = requestItem(record);
        const parents = new Set(items.map((item) => item.parent));
        const timed = items.filter((item) => !item.dot && !isPhase(item) && !(item.ai === 'agent' && parents.has(item)));
        const slowest = timed.length > 1 ? timed.reduce((longest, item) => (item.duration_ms > longest.duration_ms ? item : longest)) : null;
        const drag = state.timelineNames ? `--dbb-tl-drag:${state.timelineNames}px;` : '';
        return `<div class="dbb-timeline">
            <div class="dbb-tl-head">
                <div class="dbb-tl-legend">${kinds.map((kind) => `<span><span class="dbb-tl-icon is-${kind}">${icons[`kind-${kind}`]}</span>${timelineKinds[kind]}</span>`).join('')}</div>
                ${boot.features?.timeline_queries ? '' : '<span class="dbb-note">Queries are in the Queries tab</span>'}
                <div class="dbb-tl-zoom" role="group" aria-label="Timeline zoom">${zooms
                    .map((zoom) => `<button class="dbb-action is-small" data-action="timeline-zoom" data-zoom="${zoom}" data-focus-key="zoom-${zoom}" aria-pressed="${state.zoom === zoom}">${zoom}x</button>`)
                    .join('')}</div>
            </div>
            ${repeatedLabels(items, total)}
            <div class="dbb-tl-scroll" data-total="${total}" style="--dbb-tl-zoom:${state.zoom};--dbb-tl-tick:25%;${drag}">
                <div class="dbb-tl-resizer"><div class="dbb-tl-handle" role="separator" aria-orientation="vertical" aria-label="Name column width" aria-valuemin="160" aria-valuemax="160" aria-valuenow="160" tabindex="0" data-names-handle></div></div>
                <div class="dbb-tl-row dbb-tl-axis">
                    <span class="dbb-tl-label"><span>Span</span><span class="dbb-tl-count">${items.length + 1} rows</span></span>
                    <div class="dbb-tl-track" aria-hidden="true"></div>
                    <div class="dbb-tl-percent"></div>
                </div>
                ${timelineRows(timelineNodes(request, items), total, slowest)}
            </div>
            ${items.length ? '' : '<p class="dbb-empty">No measures or timed activity.</p>'}
        </div>`;
    }

    function covered(spans) {
        const ranges = spans.filter((span) => span.duration_ms != null).map((span) => [span.start_ms, span.start_ms + span.duration_ms]);
        let total = 0;
        let end = 0;
        for (const [start, stop] of ranges.sort((a, b) => a[0] - b[0])) {
            total += Math.max(stop - Math.max(start, end), 0);
            end = Math.max(end, stop);
        }
        return total;
    }

    function aiSummary(spans) {
        const failedRun = (span, index) => span.kind === 'agent' && spans.some((child) => child.parent === index && child.error);
        const counted = spans.map((span, index) => (span.kind === 'agent' || aiMedia(span) ? totalTokens(aiUsage(spans, index)) : 0));
        return [
            ['Duration', ms(covered(spans))],
            ['Tokens', tokenCount(counted.reduce((total, value) => total + value, 0))],
            ['LLM calls', spans.filter((span) => span.kind === 'model').length],
            ['Tool calls', spans.filter((span) => span.kind === 'tool').length],
            ['Errors', spans.filter((span, index) => span.error && !failedRun(span, index)).length],
        ];
    }

    const aiDuration = (span) => (span.duration_ms == null ? '' : ms(span.duration_ms));
    const aiError = (span) => (span.error ? `<div class="dbb-ai-error">${escape(span.error)}</div>` : '');

    function aiCalls(spans, index) {
        const rows = spans.map((span, position) => ({ span, position })).filter(({ span }) => span.parent === index);
        if (!rows.length) return '';
        const count = (value) => (value ? value : '');
        return `<table class="dbb-table dbb-ai-calls">
            <thead><tr><th>Step or tool</th><th>Input</th><th>Output</th><th>Cached</th><th>Reasoning</th><th>Finish</th><th>Duration</th></tr></thead>
            <tbody>${rows
                .sort((a, b) => a.span.start_ms - b.span.start_ms)
                .map(
                    ({ span }) => `<tr class="${span.error ? 'is-failed' : ''}">
                        <td>${kindIcon(aiKind(span), timelineKinds[aiKind(span)])}<span class="dbb-ai-name">${escape(span.name)}</span>${span.provider ? `<span class="dbb-tl-driver">${escape(span.provider)}</span>` : ''}${aiError(span)}</td>
                        <td>${count(span.usage?.input_tokens)}</td>
                        <td>${count(span.usage?.output_tokens)}</td>
                        <td>${count(span.usage?.cached_tokens)}</td>
                        <td>${count(span.usage?.reasoning_tokens)}</td>
                        <td>${escape(span.finish_reason ?? '')}</td>
                        <td>${aiDuration(span)}</td>
                    </tr>`,
                )
                .join('')}</tbody></table>`;
    }

    function aiEntry(spans, index) {
        const span = spans[index];
        const usage = aiUsage(spans, index);
        const caller = spans[span.parent];
        const facts = [
            ['Input', usage?.input_tokens],
            ['Output', usage?.output_tokens],
            ['Cached', usage?.cached_tokens || null],
            ['Reasoning', usage?.reasoning_tokens || null],
            ['Finish', aiFinish(spans, index)],
            ['Called by tool', caller?.name],
            ['Failover', (span.failovers ?? []).join('; ') || null],
            ['Waiting for approval', (span.approvals ?? []).join(', ') || null],
        ].filter(([, value]) => value !== null && value !== undefined);
        return `<section class="dbb-ai-run ${span.error ? 'is-failed' : ''}">
            <header>${kindIcon(aiKind(span), aiMedia(span) ? span.name : 'Agent')}<strong class="dbb-ai-name">${escape(span.name)}</strong><span class="dbb-tl-driver">${escape(from(span.provider, span.model))}</span><span class="dbb-tl-ms">${aiDuration(span)}</span></header>
            ${facts.length ? `<dl>${facts.map(([key, value]) => `<div><dt>${key}</dt><dd>${escape(value)}</dd></div>`).join('')}</dl>` : ''}
            ${aiError(span)}
            ${aiCalls(spans, index)}
        </section>`;
    }

    function aiPanel(record) {
        const spans = record.ai ?? [];
        return `<div class="dbb-ai">
            <dl class="dbb-ai-summary">${aiSummary(spans)
                .map(([key, value]) => `<div class="${key === 'Errors' && value ? 'is-failed' : ''}"><dt>${key}</dt><dd>${value}</dd></div>`)
                .join('')}</dl>
            ${spans.map((span, index) => (span.kind === 'agent' || aiMedia(span) ? aiEntry(spans, index) : '')).join('')}
        </div>`;
    }

    function niceStep(minimum) {
        const power = 10 ** Math.floor(Math.log10(minimum));
        return [1, 2, 5, 10].map((factor) => factor * power).find((step) => step >= minimum * 0.9999999);
    }

    function tickLabel(value, step) {
        const unit = step >= 1000 ? 1000 : 1;
        const decimals = Math.max(0, -Math.floor(Math.log10(step / unit) + 1e-9));
        return `${(value / unit).toFixed(decimals)}${unit === 1000 ? 's' : 'ms'}`;
    }

    function placeAxis() {
        const scroller = root.querySelector('.dbb-tl-scroll');
        const axis = scroller?.querySelector('.dbb-tl-axis .dbb-tl-track');
        const width = axis?.getBoundingClientRect().width;
        if (!width) return;
        const total = Number(scroller.dataset.total);
        const step = niceStep((total * 80) / width);
        scroller.style.setProperty('--dbb-tl-tick', `${(step / total) * 100}%`);
        const count = Math.floor(total / step + 1e-9);
        axis.innerHTML = Array.from({ length: count + 1 }, (_, tick) => `<span style="left:${((tick * step) / total) * 100}%">${tickLabel(tick * step, step)}</span>`).join('');
        const right = axis.getBoundingClientRect().right;
        for (const mark of axis.children) if (mark.getBoundingClientRect().right > right + 0.5) mark.style.translate = '-100% 0';
    }

    function placeHandle() {
        const scroller = root.querySelector('.dbb-tl-scroll');
        const handle = scroller?.querySelector('.dbb-tl-handle');
        if (!handle) return;
        handle.style.height = `${scroller.scrollHeight}px`;
        handle.setAttribute('aria-valuenow', String(Math.round(namesWidth())));
        handle.setAttribute('aria-valuemax', String(namesMax()));
    }

    const namesMax = () => Math.max(160, Math.floor(root.querySelector('.dbb-timeline').getBoundingClientRect().width / 2));

    const namesWidth = () => root.querySelector('.dbb-tl-axis .dbb-tl-label').getBoundingClientRect().width;

    function resizeNames(width) {
        const scroller = root.querySelector('.dbb-tl-scroll');
        scroller.style.setProperty('--dbb-tl-drag', `${Math.round(Math.min(Math.max(width, 160), namesMax()))}px`);
        placeTimeline();
    }

    function keepNames() {
        state.timelineNames = Math.round(namesWidth());
        save();
    }

    function resetNames() {
        root.querySelector('.dbb-tl-scroll').style.removeProperty('--dbb-tl-drag');
        state.timelineNames = null;
        save();
        placeTimeline();
    }

    function fitLabel(label, time) {
        const dropped = [];
        for (const step of ['self', 'tokens', 'detail', 'chip', 'slowest', 'time']) {
            if (time.getBoundingClientRect().right <= label.getBoundingClientRect().right + 0.5) return;
            dropped.push(step);
            label.dataset.drop = dropped.join(' ');
        }
    }

    function placeDurations() {
        const scroller = root.querySelector('.dbb-tl-scroll');
        if (!scroller) return;
        const rows = [...scroller.querySelectorAll('.dbb-tl-row[data-tip]')]
            .map((row) => ({
                label: row.querySelector('.dbb-tl-label'),
                track: row.querySelector('.dbb-tl-track'),
                bar: row.querySelector('.dbb-tl-bar'),
                time: row.querySelector('.dbb-tl-time'),
                left: row.querySelector('.dbb-tl-edge.is-left'),
                right: row.querySelector('.dbb-tl-edge.is-right'),
            }))
            .filter(({ time }) => time);
        for (const { track, time } of rows) if (time.parentElement !== track) track.append(time);
        const names = scroller.querySelector('.dbb-tl-label').getBoundingClientRect().right;
        const edge = scroller.getBoundingClientRect().right;
        const places = rows.map(({ track, bar, time }) => {
            const space = track.getBoundingClientRect();
            const box = bar.getBoundingClientRect();
            const width = time.getBoundingClientRect().width;
            const gap = 6;
            const from = Math.max(space.left, names);
            const to = Math.min(space.right, edge);
            if (box.right <= from + 0.5) return { side: 'before' };
            if (box.left >= to - 0.5) return { side: 'after' };
            if (box.right + gap + width <= to) return { side: 'right', left: box.right - space.left + gap };
            if (box.left - gap - width >= from) return { side: 'left', left: box.left - space.left - gap - width };
            return { side: 'name' };
        });
        rows.forEach(({ label, time, left, right }, index) => {
            const { side, left: at } = places[index];
            time.dataset.side = side;
            time.style.left = at === undefined ? '' : `${at}px`;
            label.dataset.drop = '';
            if (side === 'name') {
                label.append(time);
                fitLabel(label, time);
            }
            left.hidden = side !== 'before';
            right.hidden = side !== 'after';
        });
        rows.forEach(({ track, left, right }) => {
            const space = track.getBoundingClientRect();
            const room = Math.min(space.right, edge) - Math.max(space.left, names);
            for (const mark of [left, right]) if (!mark.hidden && mark.offsetWidth > room) mark.hidden = true;
        });
    }

    function placeTimeline() {
        placeAxis();
        placeDurations();
        placeHandle();
    }

    const timelineResize = new ResizeObserver(placeTimeline);
    document.fonts.addEventListener('loadingdone', placeTimeline);

    function layoutTimeline() {
        timelineResize.disconnect();
        const scroller = root.querySelector('.dbb-tl-scroll');
        if (!scroller) return;
        if (state.timelineScroll?.id === state.selected) scroller.scrollLeft = state.timelineScroll.left;
        placeTimeline();
        timelineResize.observe(scroller);
    }

    function redrawTimeline() {
        const focused = document.activeElement?.dataset.focusKey;
        root.querySelector('.dbb-timeline').outerHTML = timeline(state.records.get(state.selected));
        hideTip();
        layoutTimeline();
        if (focused) root.querySelector(`[data-focus-key="${focused}"]`)?.focus({ preventScroll: true });
    }

    function selectRow(key) {
        state.timelineRow = key;
        for (const row of root.querySelectorAll('.dbb-tl-row[data-row]')) row.classList.toggle('is-selected', row.dataset.row === key);
    }

    function visibleTrack() {
        const scroller = root.querySelector('.dbb-tl-scroll');
        const track = scroller.querySelector('.dbb-tl-track').getBoundingClientRect();
        const start = track.left - scroller.getBoundingClientRect().left + scroller.scrollLeft;
        return { scroller, width: track.width, visible: Math.min(track.width, scroller.clientWidth - start) };
    }

    function zoomTimeline(zoom) {
        const before = visibleTrack();
        const center = (before.scroller.scrollLeft + before.visible / 2) / before.width;
        state.zoom = zoom;
        save();
        redrawTimeline();
        const after = visibleTrack();
        after.scroller.scrollLeft = center * after.width - after.visible / 2;
        state.timelineScroll = { id: state.selected, left: after.scroller.scrollLeft };
    }

    function toggleTimeline(key) {
        if (!state.timelineClosed.delete(key)) state.timelineClosed.add(key);
        redrawTimeline();
    }

    function showTip(row) {
        const tip = root.querySelector('.dbb-tip');
        const source = row?.querySelector('.dbb-tip-source');
        if (!tip || !source) return;
        tip.innerHTML = source.innerHTML;
        tip.hidden = false;
        const bar = row.querySelector('.dbb-tl-bar').getBoundingClientRect();
        const box = tip.getBoundingClientRect();
        const names = row.querySelector('.dbb-tl-label').getBoundingClientRect().right;
        const left = Math.min(Math.max(bar.left, names, 8), window.innerWidth - box.width - 8);
        const below = bar.bottom + 6;
        tip.style.left = `${left}px`;
        tip.style.top = `${below + box.height > window.innerHeight - 8 ? bar.top - box.height - 6 : below}px`;
    }

    function hideTip() {
        const tip = root.querySelector('.dbb-tip');
        if (tip) tip.hidden = true;
    }

    let namesDrag = null;

    root.addEventListener('pointerdown', (event) => {
        const handle = event.target.closest('.dbb-tl-handle');
        if (!handle || event.button !== 0) return;
        namesDrag = { x: event.clientX, width: namesWidth() };
        handle.setPointerCapture(event.pointerId);
        event.preventDefault();
    });

    root.addEventListener('pointermove', (event) => {
        if (namesDrag) resizeNames(namesDrag.width + event.clientX - namesDrag.x);
    });

    for (const type of ['pointerup', 'pointercancel']) {
        root.addEventListener(type, () => {
            if (!namesDrag) return;
            namesDrag = null;
            keepNames();
        });
    }

    root.addEventListener('dblclick', (event) => {
        if (event.target.closest('.dbb-tl-handle')) resetNames();
    });

    root.addEventListener('pointerover', (event) => {
        const row = event.target.closest?.('[data-tip]');
        if (row) showTip(row);
        else hideTip();
    });
    root.addEventListener('pointerleave', hideTip);
    root.addEventListener('focusin', (event) => event.target.matches?.('[data-tip]') && showTip(event.target));
    root.addEventListener('focusout', hideTip);

    const clampHeight = (height) => Math.min(Math.max(height, minHeight), window.innerHeight - 80);
    const clampWidth = (width) => Math.min(Math.max(width, minWidth), window.innerWidth - 80);

    let pointer = null;

    root.addEventListener('pointerdown', (event) => {
        const handle = event.target.closest('[data-resize], [data-drag]');
        if (!handle || event.button !== 0) return;
        pointer = { kind: handle.dataset.resize !== undefined ? 'resize' : 'drag', x: event.clientX, y: event.clientY, moved: false };
        handle.setPointerCapture(event.pointerId);
        event.preventDefault();
    });

    root.addEventListener('pointermove', (event) => {
        if (!pointer) return;
        if (pointer.kind === 'resize' && state.dock === 'bottom') {
            const header = root.querySelector('.dbb-header').offsetHeight;
            state.height = clampHeight(window.innerHeight - event.clientY - header);
            root.querySelector('.dbb-body').style.height = `${state.height}px`;
            reserveSpace();
        } else if (pointer.kind === 'resize') {
            state.width = clampWidth(state.dock === 'left' ? event.clientX : window.innerWidth - event.clientX);
            root.style.width = `${state.width}px`;
            reserveSpace();
        } else if (Math.hypot(event.clientX - pointer.x, event.clientY - pointer.y) > 4) {
            pointer.moved = true;
            root.style.translate =
                state.dock === 'bottom' ? `${event.clientX - pointer.x}px 0` : `0 ${event.clientY - pointer.y}px`;
        }
    });

    root.addEventListener('pointerup', (event) => {
        if (!pointer) return;
        if (pointer.kind === 'drag' && pointer.moved) {
            const dropped = root.getBoundingClientRect();
            state.icon[state.dock] =
                state.dock === 'bottom'
                    ? event.clientX < window.innerWidth / 2 ? 'left' : 'right'
                    : event.clientY < window.innerHeight / 2 ? 'top' : 'bottom';
            root.style.translate = '';
            render();
            snapFrom(dropped);
        }
        root.dataset.dragged = pointer.moved ? 'true' : '';
        pointer = null;
        save();
    });

    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

    function snapFrom(dropped) {
        if (reducedMotion.matches) return;
        const placed = root.getBoundingClientRect();
        root.animate(
            [{ translate: `${dropped.left - placed.left}px ${dropped.top - placed.top}px` }, { translate: '0 0' }],
            { duration: 220, easing: 'cubic-bezier(0.23, 1, 0.32, 1)' },
        );
    }

    async function copy(button) {
        const query = state.records.get(state.selected)?.queries[Number(button.dataset.index)];
        if (!query) return;
        await navigator.clipboard.writeText(query.sql);
        button.textContent = 'Copied';
        setTimeout(() => button.isConnected && (button.textContent = 'Copy'), 1200);
    }

    const ignoredSelector = '#laravel-debugbar, #dbb-annotations';
    const generatedClass = /[[\]:/()]|^(css|sc|jsx|svelte)-|^(?=.*\d)(?=.*[a-z])\w{7,}$/i;
    const stableAttributes = ['data-testid', 'data-test', 'name', 'aria-label', 'role'];
    const reactWrapper = /(Provider|Consumer|Context|Boundary)$|^(Anonymous|ForwardRef|Memo)$/;
    const layer = { box: null, hover: null, label: '', key: '' };

    const pendingCount = () => state.annotations.filter((item) => item.status === 'pending').length;

    const orderedAnnotations = () => [
        ...state.annotations.filter((item) => item.status === 'pending'),
        ...state.annotations.filter((item) => item.status !== 'pending'),
    ];

    const annotationNumber = (item) => orderedAnnotations().indexOf(item) + 1;

    const unique = (selector) => {
        try {
            return document.querySelectorAll(selector).length === 1;
        } catch {
            return false;
        }
    };

    function segment(node) {
        const tag = node.localName;
        if (node.id && unique(`#${CSS.escape(node.id)}`)) return { text: `#${CSS.escape(node.id)}`, absolute: true };
        const siblings = node.parentElement ? [...node.parentElement.children].filter((item) => item.localName === tag) : [node];
        for (const name of stableAttributes) {
            const value = node.getAttribute(name);
            if (!value) continue;
            const text = `${tag}[${name}="${CSS.escape(value)}"]`;
            if (unique(text)) return { text, absolute: true };
            if (siblings.filter((item) => item.getAttribute(name) === value).length === 1) return { text, absolute: false };
        }
        return { text: siblings.length > 1 ? `${tag}:nth-of-type(${siblings.indexOf(node) + 1})` : tag, absolute: false };
    }

    function selectorOf(element) {
        if (element === document.documentElement) return 'html';
        const parts = [];
        for (let node = element; node && node !== document.documentElement; node = node.parentElement) {
            const { text, absolute } = segment(node);
            parts.unshift(text);
            if (absolute || node === document.body || (parts.length >= 3 && unique(parts.join(' > ')))) break;
        }
        return parts.join(' > ');
    }

    const firstWord = (text) => text.split(' ')[0];

    const textOf = (element) => (element.innerText ?? element.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 120);

    function elementInfo(element) {
        return {
            tag: element.localName,
            text: textOf(element),
            id: element.id || null,
            classes: [...element.classList].filter((name) => !generatedClass.test(name)).slice(0, 6),
        };
    }

    const basename = (file) => String(file).split(/[\\/]/).pop().replace(/\.[^.]+$/, '');

    const userFile = (file) => typeof file === 'string' && file !== '' && !file.includes('node_modules');

    function* ancestry(element) {
        for (let node = element; node; node = node.parentElement) yield node;
    }

    function vueComponent(element) {
        for (const node of ancestry(element)) {
            if (!node.__vueParentComponent) continue;
            for (let instance = node.__vueParentComponent; instance; instance = instance.parent) {
                const type = instance.type;
                if (userFile(type?.__file)) return { framework: 'vue', name: type.__name || type.name || basename(type.__file), file: type.__file };
            }
            return null;
        }
        return null;
    }

    function svelteComponent(element) {
        for (const node of ancestry(element)) {
            const file = node.__svelte_meta?.loc?.file;
            if (userFile(file)) return { framework: 'svelte', name: basename(file), file };
        }
        return null;
    }

    const reactName = (type) =>
        typeof type === 'function' ? type.displayName || type.name : type && typeof type === 'object' ? type.displayName || reactName(type.render) || reactName(type.type) : '';

    function reactFiber(element) {
        for (const node of ancestry(element)) {
            const key = Object.keys(node).find((name) => name.startsWith('__reactFiber$') || name.startsWith('__reactInternalInstance$'));
            if (key) return node[key];
        }
        return null;
    }

    const stackFrame = /^\s*(?:at\s+)?(?:([\w$.]+)\s*[@(]\s*)?\(?(https?:\/\/[^\s)]+?):\d+:\d+\)?\s*$/;

    function reactStackComponent(element) {
        for (let fiber = reactFiber(element); fiber; fiber = fiber.return) {
            for (const line of fiber._debugStack?.stack?.split('\n') ?? []) {
                const match = stackFrame.exec(line);
                if (!match?.[1] || !userFile(match[2])) continue;
                return { framework: 'react', name: match[1].split('.').pop(), file: new URL(match[2]).pathname };
            }
        }
        return null;
    }

    function reactComponent(element) {
        const fromStack = reactStackComponent(element);
        if (fromStack) return fromStack;
        for (let fiber = reactFiber(element); fiber; fiber = fiber.return) {
            const name = reactName(fiber.type);
            const file = fiber._debugSource?.fileName ?? null;
            if (!name || reactWrapper.test(name) || (file && !userFile(file))) continue;
            return { framework: 'react', name, file };
        }
        return null;
    }

    function componentOf(element) {
        for (const adapter of [vueComponent, svelteComponent, reactComponent]) {
            try {
                const found = adapter(element);
                if (found) return found;
            } catch {}
        }
        return null;
    }

    function resolveElement(item) {
        const { tag, text } = item.element ?? {};
        const usable = (element) => element && !element.closest(ignoredSelector) && (!tag || element.localName === tag);
        let found = null;
        try {
            found = document.querySelector(item.selector);
        } catch {}
        if (usable(found) && (!text || textOf(found) === text)) return found;
        const anchor = item.selector.split(' > ')[0];
        let scope = document;
        try {
            if (anchor.startsWith('#')) scope = document.querySelector(anchor) ?? document;
        } catch {}
        const same = tag && text ? [...scope.querySelectorAll(tag)].filter((element) => usable(element) && textOf(element) === text) : [];
        if (same.length === 1) return same[0];
        return usable(found) && firstWord(textOf(found)) === firstWord(text ?? '') ? found : null;
    }

    function annotationRequest(method, path = '', body = null) {
        return originalFetch(`${prefix}/annotations${path}`, {
            method,
            headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken(), ...(body ? { 'Content-Type': 'application/json' } : {}) },
            body: body ? JSON.stringify(body) : undefined,
        }).catch(() => null);
    }

    let annotationsText = '';

    async function loadAnnotations() {
        const response = await annotationRequest('GET');
        if (!response?.ok) return;
        const text = await response.text();
        if (text === annotationsText) return;
        annotationsText = text;
        state.annotations = JSON.parse(text);
        render();
    }

    const refreshAnnotations = () => document.visibilityState === 'visible' && loadAnnotations();

    async function writeAnnotation(method, id, body) {
        const response = await annotationRequest(method, id ? `/${id}` : '', body);
        if (response?.ok) await loadAnnotations();
        return response;
    }

    async function copyLabelled(text, button) {
        await navigator.clipboard.writeText(text);
        const label = button.textContent;
        button.textContent = 'Copied';
        setTimeout(() => button.isConnected && (button.textContent = label), 1200);
    }

    async function annotationAction(button) {
        const { action, id } = button.dataset;
        const item = state.annotations.find((entry) => String(entry.id) === id);
        if (action === 'annotate') return setPicking(!state.picking);
        if (action === 'annotations-refresh') return loadAnnotations();
        if (action === 'annotations-copy' || action === 'annotation-copy') {
            const response = await annotationRequest('GET', `?format=markdown${action === 'annotation-copy' ? `&id=${id}` : ''}`);
            if (response?.ok) copyLabelled(await response.text(), button);
            return;
        }
        if (!item) return;
        if (action === 'annotation-delete') return writeAnnotation('DELETE', id);
        if (action === 'annotation-toggle') return writeAnnotation('PATCH', id, { status: item.status === 'pending' ? 'resolved' : 'pending' });
    }

    function annotationRow(item) {
        const component = item.component?.name
            ? `<div class="dbb-annotation-line">${escape(item.component.name)}${item.component.file ? ` ${source(item.component.file)}` : ''}</div>`
            : '';
        const files = [item.page_file, item.view_file].filter(Boolean).map((file) => `<div class="dbb-annotation-line">${source(file)}</div>`).join('');
        const missing =
            item.status === 'pending' && item.path === location.pathname && !resolveElement(item)
                ? '<div class="dbb-annotation-line is-missing">The element is not on this page anymore.</div>'
                : '';
        return `<div class="dbb-annotation ${item.status === 'pending' ? '' : 'is-resolved'}">
            <span class="dbb-annotation-number">${annotationNumber(item)}</span>
            <div class="dbb-annotation-main">
                <div class="dbb-annotation-note">${escape(item.note)}</div>
                <div class="dbb-annotation-line"><code>${escape(item.path)}</code> <code>${escape(item.selector)}</code></div>
                ${component}${files}${missing}
            </div>
            <div class="dbb-annotation-actions">
                <button class="dbb-action is-small" data-action="annotation-toggle" data-id="${item.id}">${item.status === 'pending' ? 'Resolve' : 'Reopen'}</button>
                <button class="dbb-action is-small" data-action="annotation-copy" data-id="${item.id}">Copy</button>
                <button class="dbb-action is-small is-danger" data-action="annotation-delete" data-id="${item.id}">Delete</button>
            </div>
        </div>`;
    }

    function annotationsPanel() {
        const pending = pendingCount();
        const resolved = state.annotations.length - pending;
        return `<div class="dbb-toolbar">
                <span class="dbb-note">${pending} pending${resolved ? `, ${resolved} resolved` : ''}</span>
                <div class="dbb-spacer"></div>
                <button class="dbb-action is-small" data-action="annotations-copy" ${pending ? '' : 'disabled'}>Copy pending as markdown</button>
                <button class="dbb-action is-small" data-action="annotations-refresh">Refresh</button>
            </div>
            ${
                state.annotations.length
                    ? `<div class="dbb-annotation-list">${orderedAnnotations().map(annotationRow).join('')}</div>`
                    : '<p class="dbb-empty">No annotations yet. Press Annotate, then click an element on the page.</p>'
            }`;
    }

    function area() {
        const covered = state.view === 'minimized' ? 0 : state.dock === 'bottom' ? root.offsetHeight : root.offsetWidth;
        return {
            left: 8 + (state.dock === 'left' ? covered : 0),
            right: window.innerWidth - 8 - (state.dock === 'right' ? covered : 0),
            top: 8,
            bottom: window.innerHeight - 8 - (state.dock === 'bottom' ? covered : 0),
        };
    }

    const focusedElement = () => (state.picking ? layer.hover : state.popup?.target);

    function placeBox() {
        const { outline, label } = layer.box;
        const element = focusedElement();
        const rect = element?.isConnected ? element.getBoundingClientRect() : null;
        outline.hidden = !rect;
        label.hidden = !rect || !state.picking;
        if (!rect) return;
        Object.assign(outline.style, { left: `${rect.left}px`, top: `${rect.top}px`, width: `${rect.width}px`, height: `${rect.height}px` });
        label.textContent = layer.label;
        const above = rect.top - label.offsetHeight - 4;
        label.style.left = `${Math.min(Math.max(rect.left, 4), window.innerWidth - label.offsetWidth - 4)}px`;
        label.style.top = `${above >= 4 ? above : rect.bottom + 4}px`;
    }

    function placePopup() {
        const { popup } = layer.box;
        const target = state.popup?.target;
        if (!state.popup || popup.hidden || !target?.isConnected) return;
        const rect = target.getBoundingClientRect();
        const bounds = area();
        const { offsetWidth: width, offsetHeight: height } = popup;
        const below = rect.bottom + 8;
        const top = below + height > bounds.bottom && rect.top - 8 - height >= bounds.top ? rect.top - 8 - height : below;
        popup.style.left = `${Math.max(bounds.left, Math.min(rect.left, bounds.right - width))}px`;
        popup.style.top = `${Math.max(bounds.top, Math.min(top, bounds.bottom - height))}px`;
    }

    function placePins() {
        const bounds = area();
        const shown = state.annotations
            .filter((item) => item.status === 'pending' && item.path === location.pathname)
            .map((item) => [item, resolveElement(item)])
            .filter(([, element]) => element);
        const key = shown.map(([item]) => `${item.id}:${annotationNumber(item)}`).join();
        if (key !== layer.key) {
            layer.key = key;
            layer.box.pins.innerHTML = shown
                .map(([item]) => `<button class="dbb-pin" data-pin="${item.id}" aria-label="Annotation ${annotationNumber(item)}" title="${escape(item.note)}">${annotationNumber(item)}</button>`)
                .join('');
        }
        const targets = new Map(shown.map(([item, element]) => [String(item.id), element]));
        for (const pin of layer.box.pins.children) {
            const rect = targets.get(pin.dataset.pin).getBoundingClientRect();
            pin.hidden = !rect.width || !rect.height || rect.bottom < 0 || rect.top > bounds.bottom || rect.right < bounds.left || rect.left > bounds.right;
            pin.style.left = `${Math.min(rect.right, bounds.right)}px`;
            pin.style.top = `${Math.max(rect.top, 0)}px`;
        }
    }

    function placeLayer() {
        if (!layer.box) return;
        layer.box.root.dataset.mode = root.dataset.mode;
        placeBox();
        placePopup();
        placePins();
    }

    function setPicking(on) {
        state.picking = on;
        layer.hover = null;
        document.documentElement.classList.toggle('dbb-picking', on);
        if (on) closePopup();
        render();
    }

    function popupHtml(popup) {
        const editing = popup.annotation !== null;
        return `<code class="dbb-popup-selector" title="${escape(popup.selector)}">${escape(popup.selector)}</code>
            <textarea class="dbb-popup-note" rows="4" placeholder="What should change here?" aria-label="Note">${escape(popup.annotation?.note ?? '')}</textarea>
            <p class="dbb-popup-error" hidden></p>
            <div class="dbb-popup-actions">
                ${editing ? '<button class="dbb-popup-button is-danger" data-popup="delete">Delete</button><button class="dbb-popup-button" data-popup="resolve">Resolve</button>' : ''}
                <span class="dbb-popup-spacer"></span>
                <button class="dbb-popup-button" data-popup="cancel">Cancel</button>
                <button class="dbb-popup-button is-primary" data-popup="save" title="Cmd or Ctrl + Enter">Save</button>
            </div>`;
    }

    function openPopup(popup) {
        state.popup = popup;
        const { popup: node } = layer.box;
        node.innerHTML = popupHtml(popup);
        node.hidden = false;
        placeLayer();
        node.querySelector('textarea').focus({ preventScroll: true });
    }

    function closePopup() {
        state.popup = null;
        if (!layer.box) return;
        layer.box.popup.hidden = true;
        layer.box.popup.innerHTML = '';
        placeBox();
    }

    function select(element) {
        const selector = selectorOf(element);
        state.picking = false;
        document.documentElement.classList.remove('dbb-picking');
        render();
        openPopup({ annotation: null, target: element, selector, element: elementInfo(element), component: componentOf(element) });
    }

    function showPopupError(message) {
        const error = layer.box.popup.querySelector('.dbb-popup-error');
        error.textContent = message;
        error.hidden = false;
        placePopup();
    }

    async function savePopup() {
        const popup = state.popup;
        const note = layer.box.popup.querySelector('textarea').value.trim();
        if (!popup || !note) return showPopupError('Write a note first.');
        const response = popup.annotation
            ? await writeAnnotation('PATCH', popup.annotation.id, { note })
            : await writeAnnotation('POST', null, {
                  note,
                  url: location.href,
                  path: location.pathname,
                  selector: popup.selector,
                  element: popup.element,
                  request_id: state.page || 0,
                  component: popup.component,
              });
        if (response?.ok) return closePopup();
        const body = await response?.json().catch(() => null);
        showPopupError(body?.message ?? 'The note was not saved.');
    }

    async function popupAction(action) {
        if (action === 'cancel') return closePopup();
        if (action === 'save') return savePopup();
        const id = state.popup?.annotation?.id;
        if (!id) return;
        const response = action === 'delete' ? await writeAnnotation('DELETE', id) : await writeAnnotation('PATCH', id, { status: 'resolved' });
        if (response?.ok) closePopup();
        else showPopupError('The change was not saved.');
    }

    function swallowPick(event) {
        if (!state.picking || !(event.target instanceof Element) || event.target.closest(ignoredSelector)) return;
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        if (event.type === 'click') select(event.target);
    }

    function hoverPick(event) {
        if (!state.picking) return;
        const element = event.target instanceof Element && !event.target.closest(ignoredSelector) ? event.target : null;
        if (element !== layer.hover) {
            layer.hover = element;
            layer.label = element ? `${element.localName} ${selectorOf(element)}` : '';
        }
        placeBox();
    }

    function startAnnotations() {
        const node = document.createElement('div');
        node.id = 'dbb-annotations';
        node.innerHTML =
            '<div class="dbb-outline" hidden></div><div class="dbb-outline-label" hidden></div><div class="dbb-pins"></div><div class="dbb-popup" role="dialog" aria-label="Annotation" hidden></div>';
        document.body.insertBefore(node, root);
        layer.box = {
            root: node,
            outline: node.querySelector('.dbb-outline'),
            label: node.querySelector('.dbb-outline-label'),
            pins: node.querySelector('.dbb-pins'),
            popup: node.querySelector('.dbb-popup'),
        };

        node.addEventListener('click', (event) => {
            const pin = event.target.closest('[data-pin]');
            if (pin) {
                const item = state.annotations.find((entry) => String(entry.id) === pin.dataset.pin);
                const target = item && resolveElement(item);
                if (target) openPopup({ annotation: item, target, selector: item.selector });
                return;
            }
            const button = event.target.closest('[data-popup]');
            if (button) popupAction(button.dataset.popup);
        });

        node.addEventListener('keydown', (event) => {
            if (event.key === 'Enter' && (event.metaKey || event.ctrlKey) && event.target.matches('textarea')) {
                event.preventDefault();
                savePopup();
            }
        });

        for (const type of ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click']) window.addEventListener(type, swallowPick, true);
        window.addEventListener('pointermove', hoverPick, true);

        window.addEventListener(
            'keydown',
            (event) => {
                if (event.key !== 'Escape' || !(state.picking || state.popup)) return;
                if (state.picking) setPicking(false);
                else closePopup();
                event.stopPropagation();
            },
            true,
        );

        let frame = 0;
        const schedule = () => {
            cancelAnimationFrame(frame);
            frame = requestAnimationFrame(placeLayer);
        };
        window.addEventListener('scroll', schedule, true);
        window.addEventListener('resize', schedule);
        window.addEventListener('popstate', () => requestAnimationFrame(loadAnnotations));
        document.addEventListener('inertia:finish', () => requestAnimationFrame(loadAnnotations));
        setInterval(() => document.visibilityState === 'visible' && placeLayer(), 1000);
        window.addEventListener('focus', refreshAnnotations);
        document.addEventListener('visibilitychange', refreshAnnotations);
        setInterval(() => pendingCount() > 0 && refreshAnnotations(), 3000);
        loadAnnotations();
    }

    root.addEventListener('click', (event) => {
        const option = event.target.closest('[data-request]');
        if (option) return choose(Number(option.dataset.request));
        const copyable = event.target.closest('[data-copy]');
        if (copyable && (copyable.tagName !== 'A' || event.altKey)) {
            event.preventDefault();
            return copyText(copyable.dataset.copy, copyable);
        }
        const target = event.target.closest('button');
        const row = event.target.closest('.dbb-tl-row[data-row]');
        if (row && !target) return selectRow(state.timelineRow === row.dataset.row ? null : row.dataset.row);
        if (!target || target.form) return;
        if (root.dataset.dragged) {
            root.dataset.dragged = '';
            return;
        }
        if (target.dataset.action?.startsWith('annotation') || target.dataset.action === 'annotate') return annotationAction(target);
        if (target.dataset.action === 'picker') return state.menu ? closeMenu(true) : openMenu();
        if (target.dataset.action === 'copy') return copy(target);
        if (target.dataset.action === 'explain') return runExplain(Number(target.dataset.index));
        if (target.dataset.action === 'run') return runQuery(Number(target.dataset.index));
        if (target.dataset.action === 'forget') return forget(target);
        if (target.dataset.action === 'more') return toggleMessage(target);
        if (target.dataset.action === 'timeline-zoom') return zoomTimeline(Number(target.dataset.zoom));
        if (target.dataset.action === 'timeline-toggle') return toggleTimeline(target.dataset.key);
        if (target.dataset.action === 'logs-refresh') return loadExtra('logs');
        if (target.dataset.action === 'history-more') return fetchHistory(true);
        if (target.dataset.action === 'history-clear') return clearHistory();
        if (target.dataset.action === 'history-here') {
            state.history.here = !state.history.here;
            return fetchHistory(false);
        }
        if (target.dataset.action === 'copy-id') return copyText(String(state.selected), target);
        if (target.dataset.action === 'fullscreen') {
            state.fullscreen = !(state.fullscreen && state.view === 'open');
            state.view = 'open';
        }
        if (target.dataset.action === 'reset') resetSettings();
        if (target.dataset.action === 'duplicates') state.onlyDuplicates = !state.onlyDuplicates;
        if (target.dataset.action === 'format') state.formatSql = !state.formatSql;
        if (target.dataset.sort) state.sortQueries = target.dataset.sort;
        if (target.dataset.action === 'settings') {
            state.settings = !(state.settings && state.view === 'open');
            state.view = 'open';
        }
        if (target.dataset.view) state.view = target.dataset.view;
        if (target.dataset.theme) state.theme = target.dataset.theme;
        if (target.dataset.dock) state.dock = target.dataset.dock;
        if (target.dataset.tab) {
            state.view = state.view === 'open' && !state.settings && state.tab === target.dataset.tab ? 'collapsed' : 'open';
            state.tab = target.dataset.tab;
            state.settings = false;
            if (state.tab === 'annotations') loadAnnotations();
        }
        save();
        render();
    });

    root.addEventListener('change', (event) => {
        const { dataset } = event.target;
        if (dataset.setting === 'editor') state.editor = event.target.value || null;
        if (['hideEmpty', 'fullscreen', 'autoShow', 'poll'].includes(dataset.setting)) state[dataset.setting] = event.target.checked;
        if (dataset.filter === 'connection') state.connection = event.target.value;
        if (dataset.history === 'method') {
            state.history.method = event.target.value;
            return fetchHistory(false);
        }
        if (dataset.filter === 'level') state.filter.level = event.target.value;
        if (dataset.setting === undefined && dataset.filter === undefined) return;
        save();
        render();
    });

    const menuKeys = { ArrowDown: 1, ArrowUp: -1, Home: 'first', End: 'last' };

    root.addEventListener('keydown', (event) => {
        if (event.key === 'Escape' && !event.target.matches('.dbb-menu-search') && root.querySelector('.dbb-tl-row.is-selected')) {
            return selectRow(null);
        }
        if (event.key === 'Enter' && event.target.matches('.dbb-tl-row[data-row]')) return selectRow(event.target.dataset.row);
        if (event.target.matches('.dbb-tl-handle')) {
            const step = { ArrowLeft: -16, ArrowRight: 16 }[event.key];
            const width = { Home: 160, End: namesMax() }[event.key] ?? (step === undefined ? null : namesWidth() + step * (event.shiftKey ? 4 : 1));
            if (width === null) return;
            event.preventDefault();
            resizeNames(width);
            return keepNames();
        }
        if (event.target.matches('.dbb-picker-trigger') && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
            event.preventDefault();
            return openMenu();
        }
        if (!event.target.matches('.dbb-menu-search')) return;
        if (event.key in menuKeys) {
            event.preventDefault();
            return moveActive(menuKeys[event.key]);
        }
        if (event.key === 'Enter') {
            event.preventDefault();
            return choose(state.active);
        }
        if (event.key === 'Escape') return closeMenu(true);
        if (event.key === 'Tab') closeMenu(false);
    });

    document.addEventListener('pointerdown', (event) => {
        if (state.menu && !event.target.closest?.('#laravel-debugbar .dbb-picker')) closeMenu(false);
    });

    root.addEventListener('input', (event) => {
        if (event.target.matches('.dbb-menu-search')) {
            state.menuQuery = event.target.value;
            return refetchHistory();
        }
        if (event.target.dataset.history === 'ip') {
            state.history.ip = event.target.value;
            return refetchHistory();
        }
        if (event.target.dataset.filter !== 'q') return;
        state.filter.q = event.target.value;
        const list = root.querySelector('[data-messages]');
        const record = state.records.get(state.selected);
        if (list && record) list.innerHTML = messageRows(record);
    });

    root.addEventListener(
        'toggle',
        (event) => {
            const path = event.target.dataset?.path;
            if (!path) return;
            if (!path.includes('.')) {
                if (event.target.open) state.collapsed.delete(path);
                else state.collapsed.add(path);
            } else if (event.target.open) state.expanded.add(path);
            else state.expanded.delete(path);
        },
        true,
    );

    root.addEventListener(
        'wheel',
        (event) => {
            const strip = event.target.closest('.dbb-tabstrip');
            if (!strip || strip.scrollWidth <= strip.clientWidth || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return;
            strip.scrollLeft += event.deltaY;
            event.preventDefault();
        },
        { passive: false },
    );

    root.addEventListener(
        'scroll',
        (event) => {
            if (event.target.classList?.contains('dbb-tabstrip')) return markOverflow();
            if (event.target.classList?.contains('dbb-tl-scroll')) {
                state.timelineScroll = { id: state.selected, left: event.target.scrollLeft };
                requestAnimationFrame(placeDurations);
            }
            hideTip();
        },
        true,
    );

    window.addEventListener('resize', markOverflow);

    prefersDark.addEventListener('change', () => state.theme === 'system' && render());

    for (const name of ['inertia:navigate', 'inertia:finish']) {
        document.addEventListener(name, () => requestAnimationFrame(reserveSpace));
    }

    async function poll() {
        if (!state.poll || document.visibilityState !== 'visible') return;
        const response = await originalFetch(endpoint.replace(/\/$/, ''), { headers: { Accept: 'application/json' } }).catch(() => null);
        if (!response?.ok) return;
        const summaries = await response.json();
        const newest = Math.max(boot.id ?? 0, ...state.order);
        for (const { id } of summaries.filter((summary) => summary.id > newest).sort((a, b) => a.id - b.id)) track(id);
    }

    setInterval(poll, 2000);

    if (annotationsOn) startAnnotations();
    for (const id of stacked) track(id);
    track(boot.id, true);
    loadExtra('logs');
    loadExtra('config');
})();
