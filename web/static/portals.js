// paperless-go Shared Portal Helpers (Theme Toggle, CSRF, Toast, Clipboard)
(function () {
	const THEME_KEY = 'paperless_portal_theme';

	function applyTheme(mode) {
		if (mode === 'light' || mode === 'dark') {
			document.documentElement.setAttribute('data-theme', mode);
		} else {
			document.documentElement.removeAttribute('data-theme');
		}
		const btn = document.getElementById('themeToggleBtn');
		if (btn) {
			const isDark = mode === 'dark' || (!mode && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
			btn.setAttribute('aria-pressed', isDark ? 'true' : 'false');
			btn.dataset.currentTheme = isDark ? 'dark' : 'light';
		}
	}

	// Apply immediately on script load
	try {
		applyTheme(localStorage.getItem(THEME_KEY));
	} catch (_) {
		applyTheme(null);
	}

	document.addEventListener('DOMContentLoaded', () => {
		try {
			applyTheme(localStorage.getItem(THEME_KEY));
		} catch (_) {}

		if (window.matchMedia) {
			const mq = window.matchMedia('(prefers-color-scheme: dark)');
			const onSchemeChange = () => {
				try {
					if (!localStorage.getItem(THEME_KEY)) applyTheme(null);
				} catch (_) {
					applyTheme(null);
				}
			};
			if (mq.addEventListener) mq.addEventListener('change', onSchemeChange);
			else if (mq.addListener) mq.addListener(onSchemeChange);
		}

		const btn = document.getElementById('themeToggleBtn');
		if (btn) {
			btn.addEventListener('click', () => {
				const cur = btn.dataset.currentTheme === 'dark' ? 'dark' : 'light';
				const next = cur === 'dark' ? 'light' : 'dark';
				try {
					localStorage.setItem(THEME_KEY, next);
				} catch (_) {}
				applyTheme(next);
			});
		}

		document.addEventListener('keydown', (e) => {
			if (e.key === 'Escape') {
				const el = document.getElementById('toastNotice');
				if (el && el.style.display !== 'none') {
					el.style.display = 'none';
					clearTimeout(el._hideTimer);
				}
			}
		});
	});

	window.PaperlessPortal = {
		getCSRFToken: function () {
			const m = document.cookie.match(/(?:^|;\s*)csrftoken=([^;]+)/);
			return m ? decodeURIComponent(m[1]) : '';
		},
		postHeaders: function () {
			return {
				'Content-Type': 'application/json',
				'X-CSRFToken': window.PaperlessPortal.getCSRFToken()
			};
		},
		showToast: function (msg, isError) {
			const el = document.getElementById('toastNotice');
			if (!el) return;
			el.setAttribute('role', isError ? 'alert' : 'status');
			el.setAttribute('aria-live', isError ? 'assertive' : 'polite');
			el.textContent = msg;
			el.classList.toggle('error', !!isError);
			el.style.display = 'block';
			clearTimeout(el._hideTimer);
			el._hideTimer = setTimeout(() => { el.style.display = 'none'; }, 3400);
		},
		copyText: function (text, okMsg, failMsg) {
			if (navigator.clipboard && navigator.clipboard.writeText) {
				navigator.clipboard.writeText(text)
					.then(() => window.PaperlessPortal.showToast(okMsg || 'Copied!', false))
					.catch(() => window.PaperlessPortal.showToast(failMsg || 'Copy failed.', true));
				return;
			}
			const prevFocus = document.activeElement;
			try {
				const ta = document.createElement('textarea');
				ta.value = text;
				ta.setAttribute('readonly', '');
				ta.style.position = 'fixed';
				ta.style.opacity = '0';
				document.body.appendChild(ta);
				ta.select();
				const ok = document.execCommand('copy');
				document.body.removeChild(ta);
				if (prevFocus && prevFocus.focus) prevFocus.focus();
				window.PaperlessPortal.showToast(ok ? (okMsg || 'Copied!') : (failMsg || 'Copy failed.'), !ok);
			} catch (_) {
				if (prevFocus && prevFocus.focus) prevFocus.focus();
				window.PaperlessPortal.showToast(failMsg || 'Copy failed.', true);
			}
		}
	};
})();
