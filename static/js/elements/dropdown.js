function closeGlobalDropdown(dropdown, restoreFocus = false) {
    dropdown.classList.remove('open', 'active');
    const trigger = dropdown.querySelector('.glb-dropdown-trigger[aria-expanded]');
    if (trigger) {
        trigger.setAttribute('aria-expanded', 'false');
        if (restoreFocus) trigger.focus({ preventScroll: true });
    }
}

window.toggleGlobalDropdown = function(dropdown) {
    const target = typeof dropdown === 'string' ? document.getElementById(dropdown) : dropdown;
    if (!target) return;

    const isOpen = target.classList.contains('open') || target.classList.contains('active');

    document.querySelectorAll('.glb-dropdown.open, .glb-dropdown.active, .shp-dropdown.open, .shp-dropdown.active').forEach(d => {
        if (d !== target) {
            closeGlobalDropdown(d);
        }
    });

    target.classList.toggle('open', !isOpen);
    target.classList.toggle('active', !isOpen);
    const trigger = target.querySelector('.glb-dropdown-trigger[aria-expanded]');
    if (trigger) trigger.setAttribute('aria-expanded', String(!isOpen));
};

window.selectGlobalDropdownOption = function(dropdown, value, label, callback) {
    const target = typeof dropdown === 'string' ? document.getElementById(dropdown) : dropdown;
    if (!target) return;

    const labelEl = target.querySelector('.glb-dropdown-label, .shp-dropdown-label, #shopSortLabel, #admRoleLabel');
    const inputEl = target.querySelector('input[type="hidden"]');

    if (labelEl) labelEl.textContent = label;
    if (inputEl) {
        inputEl.value = value;
        inputEl.dispatchEvent(new Event('change', { bubbles: true }));
    }

    target.querySelectorAll('.glb-dropdown-item, .shp-dropdown-item').forEach(item => {
        const selected = item.dataset.value === String(value);
        item.classList.toggle('active', selected);
        if (item.hasAttribute('aria-pressed')) item.setAttribute('aria-pressed', String(selected));
    });

    const focusedItem = document.activeElement?.closest('.glb-dropdown-item');
    closeGlobalDropdown(target, target.contains(focusedItem));

    if (typeof callback === 'function') {
        callback(value, label);
    } else if (target.id === 'shopSortDropdown' && typeof window.fetchShopItems === 'function') {
        window.fetchShopItems(1, false);
    } else if (target.id === 'admRoleDropdown' && typeof window.fetchAdminUsers === 'function') {
        window.fetchAdminUsers(1);
    }
};

document.addEventListener('click', function(event) {
    if (!event.target.closest('.glb-dropdown') && !event.target.closest('.shp-dropdown')) {
        document.querySelectorAll('.glb-dropdown.open, .glb-dropdown.active, .shp-dropdown.open, .shp-dropdown.active').forEach(d => {
            closeGlobalDropdown(d);
        });
    }
});

document.addEventListener('keydown', function(event) {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    const dropdown = event.target.closest('.glb-dropdown.open');
    if (dropdown?.querySelector('.glb-dropdown-trigger[aria-expanded]')) {
        event.preventDefault();
        closeGlobalDropdown(dropdown, true);
    }
});

document.addEventListener('focusin', function(event) {
    document.querySelectorAll('.glb-dropdown.open').forEach(dropdown => {
        if (!dropdown.contains(event.target) && dropdown.querySelector('.glb-dropdown-trigger[aria-expanded]')) {
            closeGlobalDropdown(dropdown);
        }
    });
});

(function() {
    function closeMore(menu) {
        if (menu.contains(document.activeElement)) {
            menu.querySelector('summary').focus({preventScroll: true});
        }
        menu.open = false;
    }

    document.addEventListener('click', function(event) {
        const menu = document.querySelector('.mobmore[open]');
        if (menu && (!menu.contains(event.target) || event.target.closest('.mobmore-panel a'))) {
            closeMore(menu);
        }
    });

    document.addEventListener('focusin', function(event) {
        const menu = document.querySelector('.mobmore[open]');
        if (menu && !menu.contains(event.target)) menu.open = false;
    });

    document.addEventListener('keydown', function(event) {
        if (event.key !== 'Escape' || event.defaultPrevented) return;

        const menu = document.querySelector('.mobmore[open]');
        if (menu) {
            event.preventDefault();
            closeMore(menu);
        }
    });

    document.addEventListener('htmx:beforeHistorySave', function() {
        const menu = document.querySelector('.mobmore[open]');
        if (menu) menu.open = false;
    });
})();
