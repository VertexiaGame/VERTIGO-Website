(function () {
    async function loadGifts(dialog, signal, before = '') {
        const pages = dialog.querySelector('[data-gift-pages]');
        const status = dialog.querySelector('[role="status"]');
        const more = dialog.querySelector('[data-gift-more]');
        if (more.getAttribute('aria-disabled') === 'true') return;

        more.setAttribute('aria-disabled', 'true');
        status.textContent = 'Loading gifts…';
        status.classList.remove('err');
        try {
            const url = new URL('/gifts/received', window.location.origin);
            if (before) url.searchParams.set('before', before);
            const response = await fetch(url, { signal });
            if (!response.ok) {
                throw new Error(response.status === 401 ? 'Log in to see your gifts.' : 'Could not load gifts.');
            }
            const content = new DOMParser().parseFromString(await response.text(), 'text/html');
            const page = content.querySelector('[data-gift-next]');
            if (!page) throw new Error('Could not load gifts.');
            if (signal.aborted || !dialog.open) return;

            const moveFocus = document.activeElement === more;
            pages.append(page);
            window.htmx?.process(page);
            more.value = page.dataset.giftNext;
            more.hidden = more.value === '0';
            more.firstElementChild.textContent = 'Load more';
            status.textContent = '';
            if (before || moveFocus) page.focus();
        } catch (error) {
            if (signal.aborted) return;
            status.textContent = error.message || 'Could not load gifts.';
            status.classList.add('err');
            more.firstElementChild.textContent = 'Try again';
            more.hidden = false;
        } finally {
            if (!signal.aborted) more.removeAttribute('aria-disabled');
        }
    }

    document.addEventListener('click', event => {
        const opener = event.target.closest('[data-gift-open]');
        if (opener) {
            const dialog = document.getElementById(opener.dataset.giftOpen);
            if (!dialog || dialog.open) return;

            const mobileMenu = opener.closest('.mobmore');
            const returnFocus = mobileMenu?.querySelector('summary') ||
                opener.closest('#userDropdown')?.parentElement.querySelector('.pfpbtn');
            if (mobileMenu) mobileMenu.open = false;
            dialog.showModal();
            dialog.addEventListener('close', () => {
                const currentOpener = opener.isConnected ? opener : document.querySelector('[data-gift-open="shopGiftDialog"]');
                const trigger = returnFocus || currentOpener || document.querySelector('.shpitm-title');
                trigger?.focus();
            }, { once: true });
            if (dialog.id !== 'receivedGifts') return;

            const controller = new AbortController();
            const more = dialog.querySelector('[data-gift-more]');
            dialog.querySelector('[data-gift-pages]').replaceChildren();
            more.value = '';
            more.hidden = true;
            more.removeAttribute('aria-disabled');
            more.addEventListener('click', () => loadGifts(dialog, controller.signal, more.value), {
                signal: controller.signal
            });
            dialog.addEventListener('close', () => controller.abort(), { once: true });
            loadGifts(dialog, controller.signal);
            return;
        }
        event.target.closest('[data-gift-close]')?.closest('dialog')?.close();
    });
})();
