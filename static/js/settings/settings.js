window.usernameChangesLeft = 2;
window.pendingUsernameChange = null;

window.updateHeaderVertices = function(bucks) {
    if (bucks === undefined || bucks === null) return;
    const elements = document.querySelectorAll('#userVerticesCount, .sbtnvrt .navtxt');
    elements.forEach(el => {
        el.textContent = bucks;
    });
};

window.openUsernameModal = function(newUsername) {
    window.pendingUsernameChange = newUsername;
    const changesLeft = window.usernameChangesLeft !== undefined ? window.usernameChangesLeft : 2;
    const safeUsername = window.escapeHTML ? window.escapeHTML(newUsername) : newUsername;

    window.showModal({
        title: 'Hold up!',
        bodyStyle: 'gap: 16px;',
        body: `
            <p style="font-family: 'Ubuntu', sans-serif; font-size: 14px; color: #3D3D3D; line-height: 1.5; margin: 0;">
                Are you sure you want to change your username to <strong>${safeUsername}</strong> for <span class="vrthl"><img src="/static/useful/icons/verticec.png" class="vrtico" alt="">100 Vertices</span>? You have <strong>${changesLeft}</strong> username changes left for the next 3 days!
            </p>
            <div style="display: flex; justify-content: flex-end; gap: 8px; margin-top: 4px;">
                <button type="button" class="primary hpyerr hpyinl hpysm" onclick="window.closeModal()">
                    <span>Cancel</span>
                </button>
                <button type="button" class="primary hpyprim hpyinl hpysm" onclick="window.confirmUsernameChange()">
                    <span>Confirm</span>
                </button>
            </div>
        `
    });
};

window.confirmUsernameChange = function() {
    const newUsername = window.pendingUsernameChange;
    window.closeModal();
    if (newUsername) {
        window.executeUsernameChange(newUsername);
    }
};

window.executeUsernameChange = function(newUsername) {
    const form = document.getElementById('changeUsernameForm');
    if (!form) return;

    const formData = new FormData(form);
    const submitBtn = form.querySelector('button[type="submit"]');
    if (submitBtn) submitBtn.disabled = true;

    clearFormMessages(form);

    fetch(form.action, {
        method: 'POST',
        body: formData,
        headers: {
            'Accept': 'application/json',
            'X-Requested-With': 'XMLHttpRequest'
        }
    })
    .then(res => res.json())
    .then(data => {
        if (submitBtn) submitBtn.disabled = false;

        if (data.error) {
            showFormError(form, data.error);
        } else if (data.success) {
            showFormSuccess(form, data.success);

            const usernameInput = form.querySelector('input[name="username"]');
            if (usernameInput) usernameInput.value = '';

            const curUsernameEl = document.getElementById('curUsernameText');
            if (curUsernameEl && data.username) {
                curUsernameEl.textContent = data.username;
            }
            if (data.username) {
                for (const id of ['usernameColorPreview', 'settingsProfileUsername']) {
                    const name = document.getElementById(id);
                    if (name) name.textContent = '@' + data.username;
                }
            }
            const dropdownUserEl = document.querySelector('.dropusr a');
            if (dropdownUserEl && data.username) {
                dropdownUserEl.textContent = data.username;
            }
            if (data.bucks !== undefined) {
                window.updateHeaderVertices(data.bucks);
            }
            if (data.changes_left !== undefined) {
                window.usernameChangesLeft = data.changes_left;
            }
        }
    })
    .catch(() => {
        if (submitBtn) submitBtn.disabled = false;
        showFormError(form, 'An unexpected error occurred. Please try again.');
    });
};

window.selectSocialPlatform = function(iconEl) {
    if (!iconEl) return;
    const allIcons = document.querySelectorAll('.sclico');
    allIcons.forEach(i => i.classList.remove('active'));
    iconEl.classList.add('active');

    const platform = iconEl.dataset.platform;
    const discordPanel = document.getElementById('discordSocialSettings');
    const socialEditor = document.getElementById('socialEditSettings');
    if (discordPanel) discordPanel.hidden = platform !== 'discord';
    if (socialEditor) socialEditor.hidden = platform === 'discord';
    window.updateViewportHeight();
    if (platform === 'discord') return;

    const name = iconEl.dataset.name;
    const placeholder = iconEl.dataset.placeholder;
    const val = iconEl.dataset.value || '';

    const platformInput = document.getElementById('sclPlatformInput');
    const valInput = document.getElementById('sclValInput');

    if (platformInput) platformInput.value = platform;
    if (valInput) {
        valInput.value = val;
        valInput.placeholder = placeholder || (name + ' handle or URL');
    }
};

window.applyReducedMotion = function(on) {
    document.documentElement.classList.toggle('reduced-motion', !!on);
};

window.applyBgdimDisable = function(on) {
    document.documentElement.classList.toggle('no-bgdim', !!on);
};

window.applyCustomCSS = function(cssText) {
    const css = (cssText || '').trim();
    let styleEl = document.getElementById('userCustomCSS');
    if (css === '') {
        if (styleEl) styleEl.remove();
        return;
    }
    if (!styleEl) {
        styleEl = document.createElement('style');
        styleEl.id = 'userCustomCSS';
        document.head.appendChild(styleEl);
    }
    styleEl.textContent = css;
};

function showSettingsMessage(elementId, ok, message) {
    const msg = document.getElementById(elementId);
    if (!msg) return;
    msg.classList.remove('visible', 'frminsuc', 'frminerr');
    msg.classList.add(ok ? 'frminsuc' : 'frminerr');
    msg.textContent = message;
    requestAnimationFrame(() => msg.classList.add('visible'));
    if (ok) autoDismissSettingsMessage();
}

function initUsernameColor() {
    const form = document.getElementById('usernameColorForm');
    if (!form || form.dataset.colorBound) return;
    form.dataset.colorBound = '1';

    const hex = form.elements.username_color;
    const swatch = form.querySelector('#usernameColorSwatch');
    const preview = form.querySelector('#usernameColorPreview');
    const reset = form.querySelector('#resetUsernameColor');
    const defaultSwatch = '#7423cb';
    let picker;
    const updatePreview = () => {
        const value = hex.value.trim().replace(/^#/, '');
        const color = /^[0-9a-f]{6}$/i.test(value) ? '#' + value : '';
        swatch.style.backgroundColor = color;
        preview.style.setProperty('--username-color', color);
        preview.classList.toggle('username-colored', Boolean(color));
        reset.disabled = !hex.value;
    };
    hex.addEventListener('input', updatePreview);
    reset.addEventListener('click', () => {
        hex.value = '';
        picker?.setColor(defaultSwatch);
        updatePreview();
    });
    updatePreview();

    if (!window.iro || typeof window.GlobalColorPicker !== 'function') return;
    const panel = form.querySelector('#usernameColorPanel');
    const trigger = form.querySelector('#usernameColorTrigger');
    const close = form.querySelector('#closeUsernameColor');
    picker = new window.GlobalColorPicker(form.querySelector('#usernameColorPicker'), {
        initialColor: hex.value || defaultSwatch,
        onChange(color) {
            hex.value = color;
            updatePreview();
        }
    });
    picker.hexInput.pattern = '#?[0-9A-Fa-f]{6}';
    picker.hexInput.required = true;
    form.querySelector('#usernameColorFallback').hidden = true;
    form.querySelector('#usernameColorControls').hidden = false;

    const pickerInputs = panel.querySelectorAll('input');
    const setOpen = (open, restoreFocus = false) => {
        panel.classList.toggle('open', open);
        trigger.classList.toggle('active', open);
        trigger.setAttribute('aria-expanded', String(open));
        pickerInputs.forEach(input => { input.disabled = !open; });
        if (!open) picker.setColor(hex.value || defaultSwatch);
        if (restoreFocus) trigger.focus();
        window.updateViewportHeight();
    };
    setOpen(false);
    trigger.addEventListener('click', () => setOpen(!panel.classList.contains('open')));
    close.addEventListener('click', () => setOpen(false, true));
    form.addEventListener('keydown', event => {
        if (event.key === 'Escape' && panel.classList.contains('open')) {
            event.preventDefault();
            setOpen(false, true);
        }
    });
}

function initPersonalization() {
    const motionBox = document.querySelector('#personalizationForm input[name="reduced_motion"]');
    if (motionBox) {
        motionBox.onchange = () => window.applyReducedMotion(motionBox.checked);
    }

    const bgdimBox = document.querySelector('#personalizationForm input[name="disable_bgdim"]');
    if (bgdimBox) {
        bgdimBox.onchange = () => window.applyBgdimDisable(bgdimBox.checked);
    }

    const onekoBox = document.querySelector('#personalizationForm input[name="enable_oneko"]');
    if (onekoBox) {
        onekoBox.onchange = () => window.setOneko(onekoBox.checked);
    }

    initCSSEditor();
}

function initCSSEditor() {
    const cssBox = document.querySelector('#tab-personalization.active #personalizationCSS');
    if (!cssBox || cssBox.nextElementSibling?.CodeMirror) return;

    if (!window.CodeMirror?.modes.css) return;
    const styles = document.getElementById('personalizationEditorStyles');
    try {
        if (!styles?.sheet?.cssRules.length) return;
    } catch {
        return;
    }

    if (document.activeElement === cssBox) {
        cssBox.addEventListener('blur', initCSSEditor, { once: true });
        return;
    }

    const editor = window.CodeMirror.fromTextArea(cssBox, {
        mode: 'css',
        lineNumbers: true
    });
    editor.getInputField().setAttribute('aria-labelledby', cssBox.getAttribute('aria-labelledby'));
}

window.updateViewportHeight = function() {
    const activeContent = document.querySelector('.settabcntnt.active');
    const viewport = document.querySelector('.settabvwp');
    if (activeContent && viewport) {
        viewport.style.height = activeContent.offsetHeight + 'px';
    }
};

window.updateSettingsTabIndicator = function() {
    const indicator = document.querySelector('.tabind');
    const activeTab = document.querySelector('.tabbtn.active');
    if (indicator && activeTab) {
        indicator.style.left = activeTab.offsetLeft + 'px';
        indicator.style.width = activeTab.offsetWidth + 'px';
        indicator.style.height = activeTab.offsetHeight + 'px';
        indicator.style.top = activeTab.offsetTop + 'px';
    }
};

window.switchSettingsTab = function(tabName, event) {
    const tabs = Array.from(document.querySelectorAll('.tabbtn'));
    const clickedTab = event.currentTarget;

    if (clickedTab.classList.contains('active')) return;

    const currentContent = document.querySelector('.settabcntnt.active');
    const targetContent = document.getElementById('tab-' + tabName);
    if (!targetContent) return;

    dismissSettingsMessages();
    if (window.setMsgTimer) {
        clearTimeout(window.setMsgTimer);
        window.setMsgTimer = null;
    }

    tabs.forEach(tab => tab.classList.remove('active'));
    clickedTab.classList.add('active');

    window.updateSettingsTabIndicator();

    const viewport = document.querySelector('.settabvwp');
    const currentHeight = currentContent ? currentContent.offsetHeight : 0;

    viewport.style.height = currentHeight + 'px';
    viewport.offsetHeight;

    if (currentContent) {
        currentContent.classList.remove('active');
    }
    targetContent.classList.add('active');
    if (tabName === 'personalization') {
        initCSSEditor();
    }

    const newHeight = targetContent.offsetHeight;
    viewport.style.height = newHeight + 'px';

    if (window.settingsHeightTimeout) {
        clearTimeout(window.settingsHeightTimeout);
    }
    window.settingsHeightTimeout = setTimeout(() => {
        viewport.style.height = '';
    }, 350);

    try {
        const url = new URL(window.location.href);
        url.searchParams.delete('tab');
        url.searchParams.delete('error');
        url.searchParams.delete('success');
        window.history.replaceState({}, document.title, url.pathname);
    } catch (e) {}
};

function dismissSettingsMessages() {
    document.querySelectorAll('.settabcnt .frminsuc.visible, .settabcnt .frminerr.visible').forEach(el => el.classList.remove('visible'));
}

function autoDismissSettingsMessage() {
    if (window.setMsgTimer) {
        clearTimeout(window.setMsgTimer);
        window.setMsgTimer = null;
    }
    window.setMsgTimer = setTimeout(() => {
        dismissSettingsMessages();
        window.setMsgTimer = null;
    }, 2000);
}

function clearFormMessages(form) {
    if (!form) return;
    form.querySelectorAll('.setinbox, .setareabox').forEach(el => el.classList.remove('inerr'));
    form.querySelectorAll('.frminerr, .frminsuc').forEach(el => el.remove());
}

function showFormError(form, message) {
    if (!form) return;
    let targetInput = null;
    const msgLower = message.toLowerCase();

    if (msgLower.includes('username')) {
        targetInput = form.querySelector('input[name="username"]');
    } else if (msgLower.includes('display name')) {
        targetInput = form.querySelector('input[name="displayname"]');
    } else if (msgLower.includes('current password')) {
        targetInput = form.querySelector('input[name="current_password"]');
    } else if (msgLower.includes('password')) {
        targetInput = form.querySelector('input[name="new_password"]');
    } else if (msgLower.includes('bio')) {
        targetInput = form.querySelector('textarea[name="bio"]');
    } else if (msgLower.includes('pronouns')) {
        targetInput = form.querySelector('input[name="pronouns"]');
    } else if (msgLower.includes('socials')) {
        targetInput = form.querySelector('input[name="value"]') || form.querySelector('input');
    }

    if (!targetInput) {
        targetInput = form.querySelector('input:not([type="hidden"]), textarea');
    }

    if (targetInput) {
        const box = targetInput.closest('.setinbox') || targetInput.closest('.setareabox');
        if (box) box.classList.add('inerr');

        const parent = targetInput.closest('.instkrw') || targetInput.closest('.ttpcnt') || targetInput.parentElement;
        let errDiv = parent.querySelector('.frminerr');
        if (!errDiv) {
            errDiv = document.createElement('span');
            errDiv.className = 'frminerr';
            parent.appendChild(errDiv);
        }
        errDiv.textContent = message;
        requestAnimationFrame(() => errDiv.classList.add('visible'));
    }
}

function showFormSuccess(form, message) {
    if (!form) return;
    let targetInput = form.querySelector('input:not([type="hidden"]), textarea');
    if (targetInput) {
        const parent = targetInput.closest('.instkrw') || targetInput.closest('.ttpcnt') || targetInput.parentElement;
        let succDiv = parent.querySelector('.frminsuc');
        if (!succDiv) {
            succDiv = document.createElement('span');
            succDiv.className = 'frminsuc';
            parent.appendChild(succDiv);
        }
        succDiv.textContent = message;
        requestAnimationFrame(() => succDiv.classList.add('visible'));
        autoDismissSettingsMessage();
    }
}


function initDiscordNotifications() {
    const form = document.getElementById('discordNotificationsForm');
    if (!form || form.dataset.initialized) return;
    form.dataset.initialized = '1';
    const detected = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
    const list = form.querySelector('#discord-notification-timezones');
    let zones = ['UTC', detected];
    if (typeof Intl.supportedValuesOf === 'function') {
        zones = [...new Set([...zones, ...Intl.supportedValuesOf('timeZone')])];
    }
    for (const zone of zones) {
        const option = document.createElement('option');
        option.value = zone;
        list.append(option);
    }
    for (const input of form.querySelectorAll('.discord-notif-timezone')) {
        if (input.dataset.saved !== 'true') input.value = detected;
    }
    for (const row of form.querySelectorAll('.discord-notif-row')) {
        const checkbox = row.querySelector('input[type="checkbox"]');
        const details = row.querySelector('details');
        const mode = row.querySelector('select[name$="_mode"]');
        const schedule = row.querySelector('.discord-notif-window');
        const refresh = () => {
            details.hidden = !checkbox.checked;
            schedule.hidden = mode.value === 'always';
            window.updateViewportHeight();
        };
        checkbox.addEventListener('change', refresh);
        mode.addEventListener('change', refresh);
        details.addEventListener('toggle', () => window.updateViewportHeight());
        refresh();
    }
}

const setupSettingsFormListeners = () => {
    document.addEventListener('submit', function(e) {
        const form = e.target;
        if (!form || !form.action) return;

        const actionPath = new URL(form.action).pathname;
        if (actionPath === '/settings/username') {
            e.preventDefault();
            const usernameInput = form.querySelector('input[name="username"]');
            const newUsername = usernameInput ? usernameInput.value : '';
            if (!newUsername) return;

            window.openUsernameModal(newUsername);
            return;
        }

        const isPersonalization = actionPath === '/settings/personalization';
        const isUsernameColor = actionPath === '/settings/username-color';
        const msgId = {
            '/settings/personalization': 'personalizationMsg',
            '/settings/privacy': 'privacyMsg',
            '/settings/username-color': 'usernameColorMsg'
        }[actionPath];
        if (msgId) {
            e.preventDefault();

            if (isPersonalization) {
                form.querySelector('#personalizationCSS + .CodeMirror')?.CodeMirror?.save();
            }
            const formData = new FormData(form);
            const submitBtn = form.querySelector('button[type="submit"]');
            if (submitBtn) submitBtn.disabled = true;

            fetch(form.action, {
                method: 'POST',
                body: formData,
                headers: {
                    'Accept': 'application/json',
                    'X-Requested-With': 'XMLHttpRequest'
                }
            })
            .then(res => res.json())
            .then(data => {
                if (submitBtn) submitBtn.disabled = false;

                if (data.error) {
                    showSettingsMessage(msgId, false, data.error);
                } else {
                    if (isPersonalization) {
                        if (typeof data.disable_snow === 'boolean') {
                            document.documentElement.toggleAttribute('data-snow-disabled', data.disable_snow);
                        }
                        const motionBox = form.querySelector('input[name="reduced_motion"]');
                        window.applyReducedMotion(motionBox ? motionBox.checked : false);
                        const bgdimBox = form.querySelector('input[name="disable_bgdim"]');
                        window.applyBgdimDisable(bgdimBox ? bgdimBox.checked : false);
                        const onekoBox = form.querySelector('input[name="enable_oneko"]');
                        window.setOneko(onekoBox ? onekoBox.checked : false);
                        if (data.custom_css !== undefined) {
                            window.applyCustomCSS(data.custom_css);
                        }
                    }
                    if (isUsernameColor && typeof data.username_color === 'string') {
                        window.setUsernameColor?.(form.dataset.userId, data.username_color);
                    }
                    showSettingsMessage(msgId, true, data.success || 'Preferences saved successfully');
                }
            })
            .catch(() => {
                if (submitBtn) submitBtn.disabled = false;
                showSettingsMessage(msgId, false, 'An unexpected error occurred. Please try again.');
            });
            return;
        }

        if (form.action.includes('/settings/displayname') ||
            form.action.includes('/settings/password') ||
            form.action.includes('/settings/bio') ||
            form.action.includes('/settings/pronouns') ||
            form.action.includes('/settings/socials')) {

            e.preventDefault();

            const formData = new FormData(form);
            const submitBtn = form.querySelector('button[type="submit"]');
            if (submitBtn) submitBtn.disabled = true;

            clearFormMessages(form);

            fetch(form.action, {
                method: 'POST',
                body: formData,
                headers: {
                    'Accept': 'application/json',
                    'X-Requested-With': 'XMLHttpRequest'
                }
            })
            .then(res => res.json())
            .then(data => {
                if (submitBtn) submitBtn.disabled = false;

                if (data.error) {
                    showFormError(form, data.error);
                } else if (data.success) {
                    showFormSuccess(form, data.success);

                    if (form.action.includes('/settings/displayname') && data.displayname) {
                        const curDisplayNameEl = document.getElementById('curDisplayNameText');
                        if (curDisplayNameEl) {
                            curDisplayNameEl.textContent = data.displayname;
                        }
                        const previewDisplayNameEl = document.getElementById('settingsProfileDisplayName');
                        if (previewDisplayNameEl) {
                            previewDisplayNameEl.textContent = data.displayname;
                        }
                    }

                    if (form.action.includes('/settings/pronouns') && data.pronouns !== undefined) {
                        const previewPronounsEl = document.getElementById('settingsProfilePronouns');
                        if (previewPronounsEl) {
                            previewPronounsEl.textContent = data.pronouns ? '(' + data.pronouns + ')' : '';
                            previewPronounsEl.hidden = !data.pronouns;
                        }
                    }

                    if (form.action.includes('/settings/password')) {
                        form.querySelectorAll('input[type="password"]').forEach(input => input.value = '');
                    }

                    if (form.action.includes('/settings/socials')) {
                        const platformInput = form.querySelector('input[name="platform"]');
                        const valInput = form.querySelector('input[name="value"]');
                        if (platformInput && valInput) {
                            const plat = platformInput.value;
                            const activeIcon = document.querySelector(`.sclico[data-platform="${plat}"]`);
                            if (activeIcon) {
                                activeIcon.dataset.value = valInput.value;
                            }
                        }
                    }
                }
            })
            .catch(() => {
                if (submitBtn) submitBtn.disabled = false;
                showFormError(form, 'An unexpected error occurred. Please try again.');
            });
        }
    });
};

const initSettings = () => {
    const container = document.querySelector('.settabcnt');
    if (!container) return;

    const leftVal = parseInt(container.dataset.usernameChangesLeft);
    window.usernameChangesLeft = !isNaN(leftVal) ? leftVal : 2;

    setTimeout(() => {
        window.updateSettingsTabIndicator();
        window.updateViewportHeight();
    }, 50);

    setTimeout(() => {
        window.updateSettingsTabIndicator();
        window.updateViewportHeight();
    }, 150);

    setTimeout(() => {
        window.updateSettingsTabIndicator();
        window.updateViewportHeight();
    }, 350);

    const activeTabContent = document.querySelector('.settabcntnt.active');
    const activeForm = activeTabContent ? activeTabContent.querySelector('form') : document.querySelector('form');

    const initialErr = container.dataset.error;
    if (initialErr && activeForm) {
        if (activeForm.id === 'usernameColorForm') showSettingsMessage('usernameColorMsg', false, initialErr);
        else showFormError(activeForm, initialErr);
    }

    const initialSuccess = container.dataset.success;
    if (initialSuccess && activeForm) {
        if (activeForm.id === 'usernameColorForm') showSettingsMessage('usernameColorMsg', true, initialSuccess);
        else showFormSuccess(activeForm, initialSuccess);
    }

    const activeSclIco = document.querySelector('.sclico.active') || document.querySelector('.sclico');
    if (activeSclIco) {
        window.selectSocialPlatform(activeSclIco);
    }

    initDiscordNotifications();
    initUsernameColor();
    initPersonalization();

    if (typeof window.initProfileBanner === 'function') {
        window.initProfileBanner();
    }
    if (initialErr || initialSuccess) {
        try {
            const url = new URL(window.location.href);
            url.searchParams.delete('error');
            url.searchParams.delete('success');
            window.history.replaceState({}, document.title, url.pathname);
        } catch (e) {}
    }
};

setupSettingsFormListeners();
initSettings();

document.addEventListener('htmx:afterSettle', initSettings);
document.addEventListener('load', event => {
    if (event.target.id === 'personalizationEditorStyles' || event.target.id === 'personalizationEditorMode') {
        initCSSEditor();
    }
}, true);

window.addEventListener('resize', () => {
    window.updateSettingsTabIndicator();
    window.updateViewportHeight();
});
