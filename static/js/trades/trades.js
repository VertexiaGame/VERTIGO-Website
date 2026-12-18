(() => {
    const form = document.querySelector('[data-trade-composer]');
    const dialog = document.querySelector('[data-trade-review]');
    if (!form || !dialog || form.dataset.tradeReady) return;
    form.dataset.tradeReady = '1';

    const limit = Number(form.dataset.slots);
    const sides = Array.from(form.querySelectorAll('[data-trade-side]'));
    const feedback = form.querySelector('[data-trade-error]');
    const reviewSides = dialog.querySelectorAll('[data-trade-review-side]');
    const send = dialog.querySelector('[data-trade-send]');

    function readSide(side) {
        const options = Array.from(side.querySelectorAll('[data-trade-item]'));
        const selected = options.filter(option => option.checked);
        side.querySelector('[data-trade-count-selected]').textContent = `${selected.length} / ${limit} selected`;
        for (const option of options) {
            option.disabled = selected.length >= limit && !option.checked;
        }
        return {
            items: selected,
            vertices: side.querySelector('[data-trade-vertices]').valueAsNumber || 0,
        };
    }

    function reviewItem(option) {
        const card = document.createElement('div');
        card.className = 'avtitm';
        for (const part of option.parentElement.querySelectorAll('.avtitmimg, .avtitmmeta')) {
            card.append(part.cloneNode(true));
        }
        return card;
    }

    for (const side of sides) {
        readSide(side);
        side.addEventListener('change', () => {
            readSide(side);
            feedback.hidden = true;
        });
    }
    form.addEventListener('submit', event => {
        if (event.submitter === send) {
            dialog.close();
            return;
        }
        event.preventDefault();
        const terms = sides.map(readSide);
        let error = '';
        if (terms.some(side => side.vertices > 0) && terms.some(side => !side.items.length)) {
            error = 'Both sides must include at least one Special when trading Vertices.';
        } else if (terms.every(side => !side.items.length)) {
            error = 'Choose at least one Special to include in the offer.';
        }
        if (error) {
            feedback.textContent = error;
            feedback.hidden = false;
            return;
        }
        terms.forEach(({items, vertices}, index) => {
            const review = reviewSides[index];
            review.querySelector('[data-trade-review-items]').replaceChildren(...items.map(reviewItem));
            review.querySelector('[data-trade-review-vertices]').hidden = !vertices;
            review.querySelector('[data-trade-review-amount]').textContent =
                `${vertices.toLocaleString()} ${vertices === 1 ? 'Vertex' : 'Vertices'}`;
            review.querySelector('[data-trade-review-empty]').hidden = !!(items.length || vertices);
        });
        dialog.showModal();
    });
    dialog.querySelector('[data-trade-edit]').addEventListener('click', () => dialog.close());
})();
