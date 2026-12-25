(function () {
    const key = "winaflpet.theme";
    const system = window.matchMedia("(prefers-color-scheme: dark)");
    const modes = {
        system: { name: "System", icon: "desktop", next: "dark" },
        dark: { name: "Dark", icon: "moon", next: "light" },
        light: { name: "Light", icon: "sun", next: "system" }
    };
    let choice = "system";
    let button;

    function apply(value) {
        choice = value === "dark" || value === "light" ? value : "system";
        const device = system.matches ? "dark" : "light";
        document.documentElement.dataset.bsTheme = choice === "system" ? device : choice;
        if (!button) return;

        const mode = modes[choice];
        const current = choice === "system" ? "System (" + modes[device].name + ")" : mode.name;
        button.title = "Appearance: " + current + ". Switch to " + modes[mode.next].name;
        button.setAttribute("aria-label", button.title);
        button.firstElementChild.className = "fas fa-" + mode.icon;
    }

    try {
        apply(localStorage.getItem(key));
    } catch {
        apply("system");
    }

    system.addEventListener("change", function () {
        if (choice === "system") apply(choice);
    });
    window.addEventListener("storage", function (event) {
        if (event.key === key || event.key === null) apply(event.newValue);
    });

    document.addEventListener("DOMContentLoaded", function () {
        button = document.querySelector(".appearance-toggle");
        if (!button) return;

        const menu = document.querySelector(".navbar-toggler");
        if (menu) {
            const compact = window.matchMedia("(max-width: 980px)");
            const account = document.querySelector(".navbar-account");
            function position() {
                const focused = document.activeElement === button;
                const target = compact.matches ? menu : account;
                target.before(button);
                if (focused) button.focus({ preventScroll: true });
            }
            compact.addEventListener("change", position);
            position();
        }

        apply(choice);
        button.hidden = false;
        button.addEventListener("click", function () {
            apply(modes[choice].next);
            try {
                if (choice === "system") localStorage.removeItem(key);
                else localStorage.setItem(key, choice);
            } catch {
                // Storage may be blocked. Keep the selection for this page.
            }
        });
    });
})();
