(function () {
    const searchInputSelector = '.pill .input, .fbd-search input[name="q"]';
    const scopes = {
        shop: {
            path: '/shop', label: 'Shop search', icon: 'cart-shopping', key: 'shop_items',
            result: item => ({ name: `${item.name} - ${item.type_name || item.type}`, path: `/shop/item/${item.id}` })
        },
        users: {
            path: '/users', label: 'User search', icon: 'user', key: 'users',
            result: user => ({ name: user.username, path: `/user/${user.id}`, userID: user.id })
        },
        clans: { path: '/clans', label: 'Clan search', icon: 'users', key: 'clans' },
        forum: { path: '/forum', label: 'Search all threads', icon: 'comments', key: 'threads' },
        play: { path: '/play', label: 'Game search', icon: 'gamepad', key: 'games' }
    };

    let searchInput;
    let dropdown;
    let searchTimer;
    let pendingSearch;
    let selectedIndex = -1;

    function getScope(input) {
        const section = window.location.pathname.split('/')[1].toLowerCase();
        if (input.closest('#assetSearch, #itemSearch, #myGamesSearch, #myClansSearch')) return null;
        switch (section) {
            case 'shop':
            case 'clans':
            case 'forum':
            case 'play':
                return scopes[section];
            default:
                return scopes.users;
        }
    }

    function searchURL(scope, query) {
        return `${scope.path}?q=${encodeURIComponent(query)}`;
    }

    function closeSearch() {
        clearTimeout(searchTimer);
        pendingSearch?.abort();
        dropdown?.classList.remove('active');
        searchInput = null;
        selectedIndex = -1;
    }

    function searchLink(path, name, className) {
        const link = document.createElement('a');
        link.className = className;
        link.href = path;
        const label = document.createElement('span');
        label.textContent = name;
        link.append(label);
        return link;
    }

    function renderResults(container, scope, query, results) {
        dropdown = container.querySelector('.srch-dropdown');
        if (!dropdown) {
            dropdown = document.createElement('div');
            dropdown.className = 'srch-dropdown';
            container.append(dropdown);
        }
        const action = searchLink(searchURL(scope, query), scope.label, 'srch-hdr srch-action-item');
        const icon = document.createElement('i');
        icon.className = `fa-solid fa-${scope.icon}`;
        icon.setAttribute('aria-hidden', 'true');
        action.prepend(icon);

        const links = results.map(result => {
            const { name, path, userID } = scope.result ? scope.result(result) : result;
            const link = searchLink(path, name, 'srch-item');
            if (userID) link.firstElementChild.dataset.usernameId = userID;
            return link;
        });
        dropdown.replaceChildren(action, ...links);
        dropdown.classList.add('active');
    }

    function queueSearch(input, delay) {
        closeSearch();
        const scope = getScope(input);
        const query = input.value.trim();
        if (!scope || !query) return;

        searchInput = input;
        const controller = new AbortController();
        pendingSearch = controller;
        searchTimer = setTimeout(async () => {
            const category = scope === scopes.play ? 'games' : scope.path.slice(1);
            const params = new URLSearchParams({ q: query, category });
            let results = [];
            try {
                const response = await fetch(`/api/v1/search?${params}`, { signal: controller.signal });
                if (response.ok) {
                    const data = await response.json();
                    results = data[scope.key] || [];
                }
            } catch {
                // Keep the full search link available if suggestions fail.
            }
            if (controller.signal.aborted || !input.isConnected || input.value.trim() !== query) return;
            renderResults(input.closest('.pill, .fbd-search'), scope, query, results);
        }, delay);
    }

    function navigate(path) {
        closeSearch();
        if (window.navigateWithHistory) {
            window.navigateWithHistory(path);
        } else {
            window.location.href = path;
        }
    }

    document.addEventListener('input', event => {
        if (event.target.matches(searchInputSelector)) queueSearch(event.target, 120);
    });

    document.addEventListener('focusin', event => {
        if (event.target.matches(searchInputSelector)) {
            event.target.setAttribute('autocomplete', 'off');
            queueSearch(event.target, 0);
        } else if (searchInput && !event.target.closest('.pill, .fbd-search')?.contains(searchInput)) {
            closeSearch();
        }
    });

    document.addEventListener('keydown', event => {
        const input = event.target;
        if (!input.matches(searchInputSelector) || event.defaultPrevented || event.isComposing) return;
        const scope = getScope(input);
        if (!scope) return;

        const links = input === searchInput && dropdown?.classList.contains('active') ? dropdown.children : [];
        if (event.key === 'Enter' && input.value.trim()) {
            event.preventDefault();
            navigate(links[selectedIndex]?.getAttribute('href') || searchURL(scope, input.value.trim()));
        } else if (event.key === 'Escape') {
            closeSearch();
        } else if (links.length && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
            event.preventDefault();
            const step = event.key === 'ArrowDown' ? 1 : -1;
            const start = selectedIndex < 0 && step === -1 ? 0 : selectedIndex;
            selectedIndex = (start + step + links.length) % links.length;
            Array.from(links).forEach((link, index) => link.classList.toggle('selected', index === selectedIndex));
            links[selectedIndex].scrollIntoView({ block: 'nearest' });
        }
    });

    document.addEventListener('click', event => {
        const link = event.target.closest('.srch-dropdown a');
        if (link && !event.defaultPrevented && event.button === 0 &&
            !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
            event.preventDefault();
            navigate(link.getAttribute('href'));
        } else if (searchInput && !event.target.closest('.pill, .fbd-search')?.contains(searchInput)) {
            closeSearch();
        }
    });

    document.addEventListener('htmx:beforeSwap', event => {
        if (event.detail.target === document.body) closeSearch();
    });
})();
