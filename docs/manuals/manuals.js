const navigation = document.querySelector('.manual-navigation');
const desktopLayout = window.matchMedia('(min-width: 768px)');
const themeToggle = document.querySelector('.theme-toggle');

const isDark = () => document.documentElement.dataset.theme === 'dark';
const themeLabel = () => themeToggle.setAttribute('aria-label', `Switch to ${isDark() ? 'light' : 'dark'} mode`);

themeToggle.addEventListener('click', () => {
    const dark = !isDark();
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    try { localStorage.setItem('kam-theme', dark ? 'dark' : 'light'); } catch {}
    themeLabel();
});

themeLabel();

function updateNavigation() {
    navigation.open = desktopLayout.matches;
}

updateNavigation();
desktopLayout.addEventListener('change', updateNavigation);

for (const table of document.querySelectorAll('article table')) {
    table.tabIndex = 0;
    table.setAttribute('aria-label', `${table.closest('section').querySelector('h2').textContent} reference table`);
}

for (const block of document.querySelectorAll('.prose pre code[class^="language-"]')) {
    const lang = block.className.replace(/^language-/, '');
    if (lang) block.parentElement.dataset.lang = lang.toUpperCase();
}

for (const diagram of document.querySelectorAll('.mermaid')) {
    diagram.tabIndex = 0;
    diagram.setAttribute('role', 'region');
    diagram.setAttribute('aria-label', `${diagram.closest('section').querySelector('h2').textContent} diagram`);
}

// The language switcher remembers the choice and navigates there, but a saved choice
// never redirects on load: a search result must land on the page it names (MONO-13).
const languageSelect = document.querySelector('#manual-lang');

if (languageSelect) {
    languageSelect.addEventListener('change', () => {
        // "nl/KAMmon.html" or "../de/KAMmon.html" names a tree; an English path names none.
        const tree = languageSelect.value.match(/(?:^|\/)([a-z]{2})\//);
        try { localStorage.setItem('kam-manual-lang', tree ? tree[1] : 'en'); } catch {}
        location.href = languageSelect.value;
    });
}