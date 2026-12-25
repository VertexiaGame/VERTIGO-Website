(function () {
    const selector = '[data-username-id]';
    const cssColor = /^#[0-9a-f]{6}$/i;
    const cache = new Map();
    const batchSize = 100;
    const lifetime = 60_000;
    let updateTimer;

    function paint(element, color) {
        if (typeof color === 'string' && cssColor.test(color)) {
            element.style.setProperty('--username-color', color);
            element.classList.add('username-colored');
        } else {
            element.style.removeProperty('--username-color');
            element.classList.remove('username-colored');
        }
    }

    function paintVisibleNames() {
        for (const element of document.querySelectorAll(selector)) {
            paint(element, cache.get(element.dataset.usernameId)?.color);
        }
    }

    async function fetchColors(ids) {
        const entries = ids.map(id => {
            const entry = { color: cache.get(id)?.color, expiresAt: Infinity };
            cache.set(id, entry);
            return entry;
        });

        try {
            const response = await fetch('/api/v1/users/username-colors?ids=' + ids.join(','));
            if (!response.ok) throw new Error('Could not load username colors.');
            const colors = await response.json();
            const expiresAt = Date.now() + lifetime;
            ids.forEach((id, index) => {
                if (cache.get(id) === entries[index]) {
                    cache.set(id, { color: colors[id], expiresAt });
                }
            });
        } catch {
            for (const entry of entries) entry.expiresAt = Date.now() + 5000;
        }
        paintVisibleNames();
    }

    function updateNames() {
        document.querySelectorAll('.prfinf.prftxtbg').forEach(window.updateUsernameColorSurface);
        const now = Date.now();
        const needed = new Set();
        const visibleIDs = new Set();
        for (const element of document.querySelectorAll(selector)) {
            const id = element.dataset.usernameId;
            const entry = cache.get(id);
            paint(element, entry?.color);
            if (!/^[1-9][0-9]{0,15}$/.test(id)) continue;
            visibleIDs.add(id);
            if (!entry || entry.expiresAt <= now) needed.add(id);
        }
        if (cache.size > 1000) {
            for (const [id, entry] of cache) {
                if (!visibleIDs.has(id) && entry.expiresAt !== Infinity) cache.delete(id);
            }
        }
        const ids = [...needed];
        for (let i = 0; i < ids.length; i += batchSize) fetchColors(ids.slice(i, i + batchSize));
    }

    window.setUsernameColor = function (userID, color) {
        cache.set(String(userID), { color, expiresAt: Date.now() + lifetime });
        paintVisibleNames();
    };

    window.updateUsernameColorSurface = function (element) {
        const channels = getComputedStyle(element).backgroundColor.match(/[\d.]+/g) || [];
        const [red, green, blue, opacity = 1] = channels.map(Number);
        const brightness = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
        const background = brightness * opacity + 200 * (1 - opacity);
        element.toggleAttribute('data-username-dark-surface', background < 120);
    };

    new MutationObserver(records => {
        for (const record of records) {
            if (record.type === 'attributes') {
                paint(record.target, cache.get(record.target.dataset.usernameId)?.color);
            }
        }
        const addedNames = records.some(record => record.type === 'attributes' ||
            Array.from(record.addedNodes).some(node => node.nodeType === Node.ELEMENT_NODE &&
                (node.matches(selector) || node.querySelector(selector))));
        if (!addedNames || updateTimer) return;
        updateTimer = setTimeout(() => {
            updateTimer = null;
            updateNames();
        }, 25);
    }).observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-username-id'] });

    updateNames();
})();
