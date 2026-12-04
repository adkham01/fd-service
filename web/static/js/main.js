// Goals Hub: small enhancements. The site works without JavaScript except cheering and following.
'use strict';

(() => {
    const toastEl = document.getElementById('toast');
    let toastTimer;

    function toast(message) {
        if (!toastEl) return;
        toastEl.textContent = message;
        toastEl.hidden = false;
        clearTimeout(toastTimer);
        toastTimer = setTimeout(() => { toastEl.hidden = true; }, 4000);
    }

    // POST a form-encoded request and read the JSON answer. A visitor whose session ended is
    // sent to the sign-in page.
    async function post(url, data) {
        const response = await fetch(url, {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded', Accept: 'application/json' },
            body: new URLSearchParams(data),
            credentials: 'same-origin',
        });
        if (response.status === 401) {
            window.location.assign('/auth/google/login');
            throw new Error('Please sign in first.');
        }
        const body = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(body.error || 'Something went wrong. Please try again.');
        return body;
    }

    // Cheer and uncheer an update.
    document.addEventListener('click', async (event) => {
        const button = event.target.closest('[data-cheer]');
        if (!button || button.disabled) return;
        const cheered = button.classList.contains('is-active');
        button.disabled = true;
        try {
            const body = await post(cheered ? '/unlike' : '/like', { update_id: button.dataset.cheer });
            button.classList.toggle('is-active', body.liked);
            button.setAttribute('aria-pressed', String(body.liked));
            button.querySelector('.cheer-label').textContent = body.liked ? 'Cheered' : 'Cheer';
            button.querySelector('[data-cheer-count]').textContent = body.count;
        } catch (error) {
            toast(error.message);
        } finally {
            button.disabled = false;
        }
    });

    // Follow and unfollow a member.
    document.addEventListener('click', async (event) => {
        const button = event.target.closest('[data-follow]');
        if (!button || button.disabled) return;
        const following = button.getAttribute('aria-pressed') === 'true';
        button.disabled = true;
        try {
            const body = await post(following ? '/unfollow' : '/follow', { username: button.dataset.username });
            button.setAttribute('aria-pressed', String(body.following));
            button.textContent = body.following ? 'Following' : 'Follow';
            button.classList.toggle('btn-primary', !body.following);
            button.classList.toggle('btn-secondary', body.following);
            document.querySelectorAll('[data-followers-count]').forEach((el) => { el.textContent = body.followers; });
            document.querySelectorAll('[data-followers-label]').forEach((el) => {
                el.textContent = body.followers === 1 ? 'follower' : 'followers';
            });
        } catch (error) {
            toast(error.message);
        } finally {
            button.disabled = false;
        }
    });

    // Ask before a destructive form is sent.
    document.addEventListener('submit', (event) => {
        const message = event.target.dataset ? event.target.dataset.confirm : '';
        if (message && !window.confirm(message)) event.preventDefault();
    });

    // Show and hide the reply form under a comment.
    document.addEventListener('click', (event) => {
        const toggle = event.target.closest('[data-reply-toggle]');
        if (!toggle) return;
        const form = document.getElementById(toggle.dataset.replyToggle);
        if (!form) return;
        const opening = form.hidden;
        form.hidden = !opening;
        toggle.setAttribute('aria-expanded', String(opening));
        if (opening) form.querySelector('textarea').focus();
    });

    // Text areas grow with what is typed.
    function autosize(textarea) {
        textarea.style.height = 'auto';
        textarea.style.height = `${textarea.scrollHeight}px`;
    }
    document.querySelectorAll('textarea[data-autosize]').forEach((textarea) => {
        autosize(textarea);
        textarea.addEventListener('input', () => autosize(textarea));
    });
})();
