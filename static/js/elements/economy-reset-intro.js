(function() {
    const offered = new WeakSet();
    const completed = new Set();
    const continueDelay = 3000;

    function rollAmount(amount, delay) {
        const value = amount.textContent;
        const accessibleValue = document.createElement('span');
        accessibleValue.className = 'economy-reset-amount-value';
        accessibleValue.textContent = value;

        const reel = document.createElement('span');
        reel.className = 'economy-reset-reel';
        reel.setAttribute('aria-hidden', 'true');

        for (const [index, character] of Array.from(value).entries()) {
            if (!/[0-9]/.test(character)) {
                reel.append(character);
                continue;
            }

            const digit = Number(character);
            const digitWindow = document.createElement('span');
            digitWindow.className = 'economy-reset-digit';
            const strip = document.createElement('span');
            strip.className = 'economy-reset-digit-strip';
            strip.textContent = Array.from({length: digit + 1}, (_, number) => number).join('\n');
            strip.style.setProperty('--digit', digit);
            strip.style.setProperty('--digit-delay', (delay + index * 24) + 'ms');
            digitWindow.append(strip);
            reel.append(digitWindow);
        }

        amount.replaceChildren(accessibleValue, reel);
    }

    async function loadResetTotals(signal) {
        try {
            const response = await fetch('/api/v1/economy-reset/summary', {signal});
            if (!response.ok) return null;
            const totals = await response.json();
            const language = document.documentElement.lang || undefined;
            const number = new Intl.NumberFormat(language);
            const percent = new Intl.NumberFormat(language, {style: 'percent', maximumFractionDigits: 2});
            const share = totals.currencyShare;
            if (!Number.isFinite(share)) return null;
            return {
                vertices: number.format(-BigInt(totals.vertices)),
                tickets: number.format(-BigInt(totals.tickets)),
                currencyShare: share > 0 && share < 0.0001 ? '<' + percent.format(0.0001) : percent.format(share),
                specials: number.format(BigInt(totals.specials)),
                ownedSpecials: number.format(BigInt(totals.ownedSpecials))
            };
        } catch {
            return null;
        }
    }

    async function showResetTotals(dialog, step, summary, signal, animate) {
        const status = step.querySelector('[role="status"]');
        const figures = await summary;
        if (signal.aborted || step.hidden) return;
        if (!figures) {
            status.textContent = 'Could not load the reset totals.';
            return;
        }
        const details = step.querySelector('[data-economy-reset-description]');
        details.querySelectorAll('[data-economy-reset-value]').forEach((value, index) => {
            value.textContent = figures[value.dataset.economyResetValue];
            if (animate) {
                rollAmount(value, value.classList.contains('economy-reset-share') ? 520 : 125 + index * 70);
            }
        });
        status.hidden = true;
        details.hidden = false;
        dialog.setAttribute('aria-describedby', details.id);
    }

    async function prepareSpecials(layer, signal) {
        const template = layer.querySelector('template').content.firstElementChild;
        const cards = [-34, 31, -22, 38, -38, 21].map((offset, index) => {
            const card = template.cloneNode(true);
            card.style.setProperty('--drop-offset', offset);
            card.style.setProperty('--drop-delay', (180 + index * 260) + 'ms');
            return card;
        });
        layer.append(...cards);

        try {
            const response = await fetch('/api/v1/shop/items?category=special&limit=' + cards.length, {signal});
            if (!response.ok) return;
            const {items} = await response.json();
            if (!layer.hidden || !Array.isArray(items)) return;

            items.slice(0, cards.length).forEach((item, index) => {
                if (!Number.isInteger(item.id) || item.id < 1 || typeof item.type !== 'string') return;
                const card = cards[index];
                const thumbnail = card.querySelector('.economy-reset-card-thumbnail');
                const fallback = thumbnail.src;
                thumbnail.addEventListener('error', () => { thumbnail.src = fallback; }, {once: true});
                thumbnail.src = '/api/v1/avatar/shop/' + encodeURIComponent(item.type) + '/' + item.id;
                card.querySelector('.economy-reset-card-name').textContent = item.name || 'Special item';
                const creator = card.querySelector('.economy-reset-card-creator');
                const name = document.createElement('span');
                if (item.creator_type === 'user') name.dataset.usernameId = item.cid;
                if (item.creator_name) {
                    name.textContent = item.creator_name;
                    creator.replaceChildren('by ', name);
                } else {
                    creator.replaceChildren();
                }
            });
        } catch {}
    }

    async function showLeaderboard(step, signal) {
        const status = step.querySelector('[role="status"]');
        try {
            const response = await fetch('/api/v1/economy-reset/leaderboard', {signal});
            if (!response.ok) throw new Error('Leaderboard unavailable');
            const leaders = await response.json();
            if (signal.aborted) return;
            if (leaders.length === 0) {
                status.textContent = 'No ranked balances yet.';
                return;
            }

            const template = step.querySelector('template').content.firstElementChild;
            const number = new Intl.NumberFormat();
            const places = leaders.map((leader, index) => {
                const place = template.cloneNode(true);
                place.style.setProperty('--bar-height', (leader.relative * 100) + '%');
                const profile = place.querySelector('a');
                const username = '@' + leader.username;
                profile.href = '/user/' + leader.userId;
                profile.setAttribute('aria-label', 'Rank ' + (index + 1) + ', ' + username);
                const label = profile.querySelector('.ttptxt');
                label.textContent = username;
                label.dataset.usernameId = leader.userId;
                const headshot = profile.querySelector('img');
                headshot.addEventListener('error', () => { headshot.src = '/static/useful/temp/pfp.png'; }, {once: true});
                headshot.src = '/api/v1/avatar/headshot/' + leader.userId + '.png';
                place.querySelector('.economy-reset-podium-rank').textContent = '#' + (index + 1);
                place.querySelector('[data-economy-reset-vertices]').textContent = number.format(leader.vertices);
                place.querySelector('[data-economy-reset-tickets]').textContent = number.format(leader.tickets);
                return place;
            });
            const chart = step.querySelector('ol');
            chart.replaceChildren(...places);
            status.hidden = true;
            chart.hidden = false;
        } catch {
            if (!signal.aborted) status.textContent = 'Could not load the leaderboard.';
        }
    }

    async function showStep(dialog, current, next, animate) {
        const page = dialog.querySelector('.mbody');
        let enterEasing;

        if (animate) {
            enterEasing = getComputedStyle(page).getPropertyValue('--ease-out').trim();
            const exit = page.animate([
                {transform: 'translateY(0)', opacity: 1},
                {transform: 'translateY(-42px)', opacity: 0}
            ], {duration: 150, easing: 'ease-in', fill: 'forwards'});
            await exit.finished.catch(() => {});
            exit.cancel();
        }

        if (!dialog.open || !dialog.isConnected) return false;

        const title = next.querySelector('h2');
        const description = next.querySelector('[data-economy-reset-description]');
        current.hidden = true;
        next.hidden = false;
        dialog.setAttribute('aria-labelledby', title.id);
        if (description && !description.hidden) {
            dialog.setAttribute('aria-describedby', description.id);
        } else {
            dialog.removeAttribute('aria-describedby');
        }
        dialog.scrollTop = 0;
        title.focus({preventScroll: true});

        if (animate) {
            page.animate([
                {transform: 'translateY(42px)', opacity: 0},
                {transform: 'translateY(0)', opacity: 1}
            ], {duration: 260, easing: enterEasing});
        }
        return true;
    }

    function bindSteps(dialog) {
        const steps = [...dialog.querySelectorAll('[data-economy-reset-step]')];
        const form = dialog.querySelector('form');
        const nextButton = dialog.querySelector('[data-economy-reset-next]');
        const done = dialog.querySelector('[data-economy-reset-done]');
        const specials = dialog.querySelector('.economy-reset-special-items');
        const controller = new AbortController();
        const summary = loadResetTotals(controller.signal);
        let current = 0;
        let timer;

        function armContinue() {
            timer = setTimeout(() => { nextButton.disabled = false; }, continueDelay);
        }

        nextButton.addEventListener('click', async () => {
            nextButton.disabled = true;
            const previous = steps[current];
            const next = steps[++current];
            const animate = !document.documentElement.classList.contains('reduced-motion')
                && !matchMedia('(prefers-reduced-motion: reduce)').matches;
            if (!await showStep(dialog, previous, next, animate)) return;

            if (next.classList.contains('economy-reset-stats') || next.classList.contains('economy-reset-specials')) {
                showResetTotals(dialog, next, summary, controller.signal, animate);
            }

            if (current === steps.length - 1) {
                nextButton.hidden = true;
                done.hidden = false;
                return;
            }

            if (next.classList.contains('economy-reset-leaderboard')) {
                dialog.querySelector('.economy-reset-burn').hidden = true;
                showLeaderboard(next, controller.signal);
            } else if (next.classList.contains('economy-reset-specials')) {
                dialog.querySelector('.economy-reset-currency-art').hidden = true;
                specials.hidden = false;
            } else {
                prepareSpecials(specials, controller.signal);
            }
            armContinue();
        });

        form.addEventListener('submit', async event => {
            event.preventDefault();
            if (done.hidden || done.disabled) return;

            const error = form.querySelector('[role="alert"]');
            error.hidden = true;
            done.disabled = true;
            try {
                const response = await fetch('/api/v1/economy-reset/complete', {
                    method: 'POST',
                    body: new URLSearchParams(new FormData(form)),
                    keepalive: true
                });
                if (!response.ok) throw new Error('Completion could not be saved');
                completed.add(dialog.dataset.userId);
                dialog.close();
            } catch {
                error.hidden = false;
                done.disabled = false;
            }
        });

        dialog.addEventListener('close', () => {
            clearTimeout(timer);
            controller.abort();
        }, {once: true});
        armContinue();
    }

    function showIntro() {
        const dialog = document.getElementById('economyResetIntro');
        if (!dialog || dialog.open || offered.has(dialog) || completed.has(dialog.dataset.userId)) return;

        dialog.showModal();
        offered.add(dialog);
        bindSteps(dialog);
    }

    document.addEventListener('DOMContentLoaded', showIntro);
    document.addEventListener('htmx:afterSettle', showIntro);
    document.addEventListener('htmx:beforeHistorySave', function() {
        const dialog = document.getElementById('economyResetIntro');
        if (dialog?.open) dialog.close();
    });
})();
