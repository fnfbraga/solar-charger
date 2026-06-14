package main

import (
	"html/template"
	"io"
)

// IndexTemplate is the landing page that boots HTMX and loads the main shell.
const IndexTemplate = `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Wallbox Controller Dashboard</title>
    <!-- Outfit Google Font -->
    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
    <link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;500;600;700;800&display=swap" rel="stylesheet">
    <!-- HTMX CDN -->
    <script src="https://unpkg.com/htmx.org@1.9.10"></script>
    <!-- Chart.js CDN -->
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <script>
        // Inline script to prevent theme flash (FOUC)
        (function() {
            const stored = localStorage.getItem('color-scheme');
            const systemDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
            const root = document.documentElement;
            if (stored === 'light' || (!stored && !systemDark)) {
                root.classList.add('light');
            } else {
                root.classList.remove('light');
            }
        })();

        function updateThemeToggleIcon(theme) {
            const btn = document.getElementById('theme-toggle-btn');
            if (!btn) return;
            if (theme === 'light') {
                btn.innerHTML = '<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>';
            } else {
                btn.innerHTML = '<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>';
            }
        }

        function toggleTheme() {
            const root = document.documentElement;
            const isLight = root.classList.toggle('light');
            const newTheme = isLight ? 'light' : 'dark';
            localStorage.setItem('color-scheme', newTheme);
            updateThemeToggleIcon(newTheme);
        }

        document.addEventListener('DOMContentLoaded', () => {
            const root = document.documentElement;
            const currentTheme = root.classList.contains('light') ? 'light' : 'dark';
            updateThemeToggleIcon(currentTheme);
        });
    </script>
    <style>
        :root {
            --color-primary: #3b82f6; /* blue */
            --color-success: #10b981; /* emerald */
            --color-warning: #f59e0b; /* amber */
            --color-danger: #ef4444;  /* red */

            /* Dark Theme Variables (default) */
            --bg-color: #0b0f19;
            --card-bg: rgba(17, 24, 39, 0.7);
            --border-color: rgba(255, 255, 255, 0.08);
            --text-primary: #f3f4f6;
            --text-secondary: #9ca3af;
            --glow-color: rgba(59, 130, 246, 0.15);
            --input-bg: rgba(255, 255, 255, 0.05);
            --log-bg: rgba(0, 0, 0, 0.4);
            --overlay-bg: rgba(11, 15, 25, 0.75);
            color-scheme: dark;
        }

        .light {
            /* Light Theme Variables */
            --bg-color: #f3f4f6;
            --card-bg: rgba(255, 255, 255, 0.85);
            --border-color: rgba(0, 0, 0, 0.08);
            --text-primary: #111827;
            --text-secondary: #4b5563;
            --glow-color: rgba(59, 130, 246, 0.08);
            --input-bg: rgba(0, 0, 0, 0.04);
            --log-bg: rgba(255, 255, 255, 0.6);
            --overlay-bg: rgba(243, 244, 246, 0.8);
            color-scheme: light;
        }

        * {
            box-sizing: border-box;
            margin: 0;
            padding: 0;
        }

        body {
            font-family: 'Outfit', sans-serif;
            background-color: var(--bg-color);
            color: var(--text-primary);
            min-height: 100vh;
            display: flex;
            flex-direction: column;
            overflow-x: hidden;
            background-image: 
                radial-gradient(circle at 10% 20%, rgba(59, 130, 246, 0.05) 0%, transparent 40%),
                radial-gradient(circle at 90% 80%, rgba(16, 185, 129, 0.05) 0%, transparent 40%);
            background-attachment: fixed;
            transition: background-color 0.3s, color 0.3s;
        }

        .light body {
            background-image: 
                radial-gradient(circle at 10% 20%, rgba(59, 130, 246, 0.03) 0%, transparent 40%),
                radial-gradient(circle at 90% 80%, rgba(16, 185, 129, 0.03) 0%, transparent 40%);
        }

        header {
            padding: 2rem 1.5rem;
            max-width: 1200px;
            width: 100%;
            margin: 0 auto;
            display: flex;
            justify-content: space-between;
            align-items: center;
            border-bottom: 1px solid var(--border-color);
        }

        .logo-container {
            display: flex;
            align-items: center;
            gap: 0.75rem;
        }

        .logo-icon {
            color: var(--color-success);
            animation: pulse-glow 3s infinite ease-in-out;
        }

        h1 {
            font-size: 1.5rem;
            font-weight: 700;
            letter-spacing: -0.025em;
            background: linear-gradient(to right, var(--text-primary), var(--text-secondary));
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
        }

        main {
            flex: 1;
            max-width: 1200px;
            width: 100%;
            margin: 0 auto;
            padding: 2rem 1.5rem;
        }

        footer {
            padding: 1.5rem;
            text-align: center;
            font-size: 0.875rem;
            color: var(--text-secondary);
            border-top: 1px solid var(--border-color);
        }

        /* Status Banner Classes */
        .status-badge {
            display: inline-flex;
            align-items: center;
            gap: 0.375rem;
            padding: 0.375rem 0.75rem;
            border-radius: 9999px;
            font-size: 0.875rem;
            font-weight: 600;
            text-transform: uppercase;
            letter-spacing: 0.05em;
            backdrop-filter: blur(4px);
        }

        .status-badge.online {
            background-color: rgba(16, 185, 129, 0.1);
            color: var(--color-success);
            border: 1px solid rgba(16, 185, 129, 0.2);
        }

        .status-badge.offline {
            background-color: rgba(239, 68, 68, 0.1);
            color: var(--color-danger);
            border: 1px solid rgba(239, 68, 68, 0.2);
        }

        .theme-btn {
            background: var(--input-bg);
            border: 1px solid var(--border-color);
            color: var(--text-primary);
            width: 38px;
            height: 38px;
            border-radius: 10px;
            display: flex;
            align-items: center;
            justify-content: center;
            cursor: pointer;
            transition: all 0.2s ease;
        }

        .theme-btn:hover {
            background: rgba(255, 255, 255, 0.08);
            border-color: var(--color-primary);
            box-shadow: 0 0 10px var(--glow-color);
            transform: translateY(-1px);
        }

        .light .theme-btn:hover {
            background: rgba(0, 0, 0, 0.08);
        }

        @keyframes pulse-glow {
            0%, 100% {
                transform: scale(1);
                filter: drop-shadow(0 0 2px rgba(16, 185, 129, 0.4));
            }
            50% {
                transform: scale(1.05);
                filter: drop-shadow(0 0 10px rgba(16, 185, 129, 0.8));
            }
        }

        /* Mobile specific layout tweaks */
        @media (max-width: 600px) {
            header {
                padding: 1.25rem 1rem;
            }
            h1 {
                font-size: 1.15rem;
            }
            .logo-icon {
                width: 24px;
                height: 24px;
            }
            .status-badge {
                font-size: 0.75rem;
                padding: 0.25rem 0.5rem;
            }
            main {
                padding: 1.25rem 0.75rem;
            }
        }
    </style>
</head>
<body>
    <header>
        <div class="logo-container">
            <svg class="logo-icon" xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"/>
                <path d="m5 3 3 2.5L5 8"/>
                <path d="m19 21-3-2.5 3-2.5"/>
            </svg>
            <h1>Wallbox Controller</h1>
        </div>
        <div style="display: flex; align-items: center; gap: 0.75rem;">
            <a href="/settings/telegram" class="theme-btn" aria-label="Telegram Settings" style="text-decoration: none;">
                <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/>
                    <circle cx="12" cy="12" r="3"/>
                </svg>
            </a>
            <button id="theme-toggle-btn" onclick="toggleTheme()" class="theme-btn" aria-label="Toggle light/dark mode">
                <!-- Icon injected dynamically -->
            </button>
            <div id="connection-status">
                <span class="status-badge online">Checking...</span>
            </div>
        </div>
    </header>

    <main>
        <!-- The dashboard container polls the backend status endpoint every {{.RefreshInterval}}s -->
        <div id="dashboard-container" 
             hx-get="/status" 
             hx-trigger="load, every {{.RefreshInterval}}s" 
             hx-target="this" 
             hx-swap="innerHTML">
            <div style="display: flex; justify-content: center; align-items: center; min-height: 300px;">
                <div style="text-align: center;">
                    <p style="color: var(--text-secondary); margin-top: 1rem;">Loading Wallbox Dashboard...</p>
                </div>
            </div>
        </div>
    </main>

    <footer>
        <p>Tuya Cloud IoT Controller &bull; Powered by Go + HTMX</p>
    </footer>
</body>
</html>
`

// StatusTemplate is the content rendered dynamically on page load and every periodic refresh.
const StatusTemplate = `
<style>
    /* Dashboard Grid Layout */
    .dashboard-grid {
        display: grid;
        grid-template-columns: repeat(12, 1fr);
        gap: 1.5rem;
    }

    .card {
        background: var(--card-bg);
        border: 1px solid var(--border-color);
        border-radius: 16px;
        padding: 1.5rem;
        backdrop-filter: blur(12px);
        transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
        position: relative;
        overflow: hidden;
    }

    .card:hover {
        border-color: rgba(59, 130, 246, 0.25);
        box-shadow: 0 10px 30px -10px rgba(0, 0, 0, 0.7), 0 0 15px var(--glow-color);
        transform: translateY(-2px);
    }

    .card-large {
        grid-column: span 8;
    }

    .card-medium {
        grid-column: span 6;
    }

    .card-small {
        grid-column: span 4;
    }

    .card-full {
        grid-column: span 12;
    }

    @media (max-width: 900px) {
        .card-large, .card-medium, .card-small {
            grid-column: span 12;
        }
    }

    /* Card Typography & Layout */
    .card-header-row {
        display: flex;
        justify-content: space-between;
        align-items: center;
        margin-bottom: 1.25rem;
    }

    .card-title {
        font-size: 0.875rem;
        font-weight: 600;
        text-transform: uppercase;
        letter-spacing: 0.05em;
        color: var(--text-secondary);
        display: flex;
        align-items: center;
        gap: 0.5rem;
    }

    .card-icon {
        color: var(--color-primary);
    }

    .card-value {
        font-size: 2.25rem;
        font-weight: 700;
        letter-spacing: -0.03em;
        margin-top: 0.5rem;
        display: flex;
        align-items: baseline;
        gap: 0.25rem;
    }

    .card-unit {
        font-size: 1.125rem;
        font-weight: 500;
        color: var(--text-secondary);
    }

    .card-subtitle {
        font-size: 0.875rem;
        color: var(--text-secondary);
        margin-top: 0.5rem;
        display: flex;
        align-items: center;
        gap: 0.375rem;
    }

    /* Active status display */
    .active-state-banner {
        display: flex;
        align-items: center;
        justify-content: space-between;
        width: 100%;
        padding: 1.25rem;
        background: rgba(255, 255, 255, 0.02);
        border-radius: 12px;
        margin-bottom: 1.5rem;
        border-left: 4px solid var(--color-primary);
    }

    .active-state-banner.charging {
        border-left-color: var(--color-success);
        background: rgba(16, 185, 129, 0.03);
    }

    .active-state-banner.fault {
        border-left-color: var(--color-danger);
        background: rgba(239, 68, 68, 0.03);
    }

    .state-info {
        display: flex;
        flex-direction: column;
        gap: 0.25rem;
    }

    .state-label {
        font-size: 0.75rem;
        text-transform: uppercase;
        letter-spacing: 0.05em;
        color: var(--text-secondary);
        font-weight: 600;
    }

    .state-value {
        font-size: 1.25rem;
        font-weight: 700;
    }

    /* Control Elements */
    .power-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 0.5rem;
        padding: 0.75rem 1.5rem;
        font-family: inherit;
        font-size: 0.95rem;
        font-weight: 600;
        border-radius: 10px;
        border: none;
        cursor: pointer;
        transition: all 0.2s ease;
        width: 100%;
        text-transform: uppercase;
        letter-spacing: 0.025em;
    }

    .power-btn.on {
        background: linear-gradient(135deg, var(--color-success) 0%, #059669 100%);
        color: #ffffff;
        box-shadow: 0 4px 14px rgba(16, 185, 129, 0.3);
    }

    .power-btn.on:hover {
        box-shadow: 0 6px 20px rgba(16, 185, 129, 0.45);
        transform: translateY(-1px);
    }

    .power-btn.off {
        background: linear-gradient(135deg, var(--color-danger) 0%, #dc2626 100%);
        color: #ffffff;
        box-shadow: 0 4px 14px rgba(239, 68, 68, 0.3);
    }

    .power-btn.off:hover {
        box-shadow: 0 6px 20px rgba(239, 68, 68, 0.45);
        transform: translateY(-1px);
    }

    /* RFID Toggle Button */
    .rfid-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 0.5rem;
        padding: 0.75rem 1.25rem;
        font-family: inherit;
        font-size: 0.9rem;
        font-weight: 600;
        border-radius: 10px;
        border: 1px solid var(--border-color);
        cursor: pointer;
        transition: all 0.2s ease;
        width: 100%;
    }
    .rfid-btn.active {
        background-color: rgba(16, 185, 129, 0.1);
        color: var(--color-success);
        border-color: rgba(16, 185, 129, 0.3);
    }
    .rfid-btn.active:hover {
        background-color: rgba(16, 185, 129, 0.18);
    }
    .rfid-btn.bypass {
        background-color: rgba(245, 158, 11, 0.1);
        color: var(--color-warning);
        border-color: rgba(245, 158, 11, 0.3);
    }
    .rfid-btn.bypass:hover {
        background-color: rgba(245, 158, 11, 0.18);
    }

    /* Slider styling */
    .slider-container {
        display: flex;
        flex-direction: column;
        gap: 0.5rem;
        width: 100%;
    }

    .slider-header {
        display: flex;
        justify-content: space-between;
        font-size: 0.825rem;
        font-weight: 600;
        text-transform: uppercase;
        color: var(--text-secondary);
    }

    .slider-input {
        -webkit-appearance: none;
        width: 100%;
        height: 6px;
        border-radius: 999px;
        background: rgba(255, 255, 255, 0.1);
        outline: none;
        cursor: pointer;
        margin: 0.5rem 0;
    }

    .slider-input::-webkit-slider-thumb {
        -webkit-appearance: none;
        width: 20px;
        height: 20px;
        border-radius: 50%;
        background: var(--color-primary);
        box-shadow: 0 0 8px rgba(59, 130, 246, 0.5);
        transition: transform 0.1s;
    }

    .slider-input::-webkit-slider-thumb:hover {
        transform: scale(1.2);
    }

    .select-dropdown {
        width: 100%;
        background-color: rgba(255, 255, 255, 0.05);
        border: 1px solid var(--border-color);
        color: var(--text-primary);
        font-family: inherit;
        padding: 0.75rem;
        border-radius: 10px;
        font-size: 0.95rem;
        font-weight: 500;
        cursor: pointer;
        outline: none;
        transition: border-color 0.2s;
    }

    .select-dropdown:focus {
        border-color: var(--color-primary);
    }

    /* Sub-grid for Phase details */
    .phase-grid {
        display: grid;
        grid-template-columns: repeat(3, 1fr);
        gap: 0.75rem;
        margin-top: 1rem;
    }

    .phase-indicator {
        background-color: rgba(255, 255, 255, 0.02);
        border: 1px solid var(--border-color);
        padding: 0.5rem;
        border-radius: 8px;
        text-align: center;
    }

    .phase-name {
        font-size: 0.675rem;
        text-transform: uppercase;
        color: var(--text-secondary);
        font-weight: 600;
    }

    .phase-val {
        font-size: 0.95rem;
        font-weight: 700;
        margin-top: 0.125rem;
    }

    /* Temperature gauge/bar */
    .temp-bar-container {
        width: 100%;
        height: 6px;
        background-color: rgba(255, 255, 255, 0.05);
        border-radius: 999px;
        margin-top: 1rem;
        position: relative;
        overflow: hidden;
    }

    .temp-bar-fill {
        height: 100%;
        border-radius: 999px;
        background: linear-gradient(to right, var(--color-primary), var(--color-warning), var(--color-danger));
        transition: width 0.5s ease-out;
    }

    /* Spin animation for spinner */
    .spinner {
        animation: spin 1s linear infinite;
        display: inline-block;
    }

    @keyframes spin {
        from { transform: rotate(0deg); }
        to { transform: rotate(360deg); }
    }

    /* Tooltip styling */
    .refresh-badge {
        position: absolute;
        top: 1rem;
        right: 1.5rem;
        font-size: 0.75rem;
        color: var(--text-secondary);
        display: flex;
        align-items: center;
        gap: 0.25rem;
    }

    .pulse-dot {
        width: 6px;
        height: 6px;
        border-radius: 50%;
        background-color: var(--color-success);
        box-shadow: 0 0 8px var(--color-success);
        animation: pulse 2s infinite;
    }

    @keyframes pulse {
        0% { transform: scale(0.9); opacity: 0.6; }
        50% { transform: scale(1.2); opacity: 1; }
        100% { transform: scale(0.9); opacity: 0.6; }
    }

    /* Mobile Responsive Overrides */
    @media (max-width: 600px) {
        .dashboard-grid {
            gap: 1rem;
        }

        .card {
            padding: 1.25rem 1rem;
        }

        .card-value {
            font-size: 1.85rem;
        }

        .active-state-banner {
            padding: 1rem;
            margin-bottom: 1rem;
        }

        .state-value {
            font-size: 1.1rem;
        }

        /* Stack phase properties vertically instead of cramming them in 3-columns */
        .phase-grid {
            grid-template-columns: 1fr;
            gap: 0.5rem;
        }

        .phase-indicator {
            display: flex;
            justify-content: space-between;
            align-items: center;
            padding: 0.625rem 0.875rem;
            text-align: left;
        }

        .phase-val {
            margin-top: 0;
            font-size: 0.9rem;
        }

        .refresh-badge {
            top: 0.75rem;
            right: 1rem;
        }
    }

    .solar-metrics-grid {
        display: grid;
        grid-template-columns: repeat(4, 1fr);
        gap: 1rem;
    }
    @media (max-width: 600px) {
        .solar-metrics-grid {
            grid-template-columns: repeat(2, 1fr);
        }
    }

    /* Segment Control */
    .segment-control {
        display: flex;
        background: var(--input-bg);
        border: 1px solid var(--border-color);
        padding: 4px;
        border-radius: 12px;
        gap: 4px;
    }

    .segment-btn {
        background: transparent;
        border: none;
        padding: 0.55rem 1.25rem;
        font-family: inherit;
        font-size: 0.85rem;
        font-weight: 600;
        color: var(--text-secondary);
        border-radius: 8px;
        cursor: pointer;
        transition: all 0.2s ease;
        display: inline-flex;
        align-items: center;
        gap: 0.375rem;
    }

    .segment-btn:hover {
        color: var(--text-primary);
    }

    .segment-btn.active {
        background: var(--color-primary);
        color: #ffffff;
        box-shadow: 0 4px 12px rgba(59, 130, 246, 0.3);
    }

    .mode-icon-container {
        width: 42px;
        height: 42px;
        border-radius: 10px;
        display: flex;
        align-items: center;
        justify-content: center;
        transition: all 0.3s ease;
    }

    .mode-icon-container.smart {
        background: rgba(16, 185, 129, 0.1);
        color: var(--color-success);
        border: 1px solid rgba(16, 185, 129, 0.2);
    }

    .mode-icon-container.manual {
        background: rgba(59, 130, 246, 0.1);
        color: var(--color-primary);
        border: 1px solid rgba(59, 130, 246, 0.2);
    }

    /* Card Overlays */
    .card-overlay {
        position: absolute;
        top: 0;
        left: 0;
        width: 100%;
        height: 100%;
        background: var(--overlay-bg);
        backdrop-filter: blur(6px);
        -webkit-backdrop-filter: blur(6px);
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        gap: 0.75rem;
        z-index: 10;
        border-radius: 16px;
        padding: 1.5rem;
        text-align: center;
        animation: overlayFadeIn 0.2s ease-out;
    }

    @keyframes overlayFadeIn {
        from { opacity: 0; }
        to { opacity: 1; }
    }

    .overlay-icon {
        color: var(--color-primary);
        animation: overlayPulse 3s infinite ease-in-out;
    }

    @keyframes overlayPulse {
        0%, 100% { transform: scale(1); opacity: 0.8; }
        50% { transform: scale(1.08); opacity: 1; }
    }

    .card-overlay p {
        font-size: 0.95rem;
        font-weight: 600;
        color: var(--text-primary);
    }

    .overlay-action-btn {
        background: linear-gradient(135deg, var(--color-primary) 0%, #1d4ed8 100%);
        color: #ffffff;
        border: none;
        padding: 0.55rem 1.25rem;
        font-family: inherit;
        font-size: 0.85rem;
        font-weight: 600;
        border-radius: 8px;
        cursor: pointer;
        transition: all 0.2s;
        box-shadow: 0 4px 12px var(--glow-color);
    }

    .overlay-action-btn:hover {
        transform: translateY(-1px);
        box-shadow: 0 6px 16px var(--glow-color);
        filter: brightness(1.15);
    }

    .light .overlay-action-btn {
        color: #ffffff;
    }
</style>

<!-- Update connection status indicator in header -->
<div id="connection-status" hx-swap-oob="innerHTML">
    <span class="status-badge {{.OnlineState}}">{{.OnlineState}}</span>
</div>

<!-- Segmented Mode Control Card at the very top -->
<div class="card card-full" style="margin-bottom: 0.5rem; padding: 1.25rem 1.75rem; display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 1rem;">
    <div style="display: flex; align-items: center; gap: 0.75rem;">
        <div class="mode-icon-container {{if .SmartModeEnabled}}smart{{else}}manual{{end}}">
            {{if .SmartModeEnabled}}
            <svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>
            </svg>
            {{else}}
            <svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><line x1="19" y1="8" x2="19" y2="14"/><line x1="22" y1="11" x2="16" y2="11"/>
            </svg>
            {{end}}
        </div>
        <div>
            <span class="state-label">System Control Mode</span>
            <div style="font-size: 1.2rem; font-weight: 700; background: linear-gradient(to right, var(--text-primary), var(--text-secondary)); -webkit-background-clip: text; -webkit-text-fill-color: transparent;">
                {{if .SmartModeEnabled}}Smart Eco Charging{{else}}Manual Grid Charging{{end}}
            </div>
        </div>
    </div>
    <div class="segment-control">
        <button hx-post="/control/smart-mode?value=true" hx-target="#dashboard-container" class="segment-btn {{if .SmartModeEnabled}}active{{end}}">
            <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>
            </svg>
            Smart Solar
        </button>
        <button hx-post="/control/smart-mode?value=false" hx-target="#dashboard-container" class="segment-btn {{if not .SmartModeEnabled}}active{{end}}">
            <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><line x1="19" y1="8" x2="19" y2="14"/><line x1="22" y1="11" x2="16" y2="11"/>
            </svg>
            Manual Mode
        </button>
    </div>
</div>

<div class="active-state-banner {{.WorkStateClass}}">
    <div class="state-info">
        <span class="state-label">Charger State</span>
        <span class="state-value">{{.WorkState}}</span>
    </div>
    <div class="state-info" style="align-items: flex-end;">
        <span class="state-label">Charging Mode</span>
        <span class="state-value" style="font-size: 1rem; color: var(--color-primary);">{{.WorkMode}}</span>
    </div>
</div>

<div class="dashboard-grid">
    <!-- Card 0: Smart Charging & Solar Monitor -->
    <div class="card card-full">
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--color-warning)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="4"/>
                <path d="M12 2v2"/>
                <path d="M12 20v2"/>
                <path d="m4.93 4.93 1.41 1.41"/>
                <path d="m17.66 17.66 1.41 1.41"/>
                <path d="M2 12h2"/>
                <path d="M20 12h2"/>
                <path d="m6.34 17.66-1.41 1.41"/>
                <path d="m19.07 4.93-1.41 1.41"/>
            </svg>
            Smart Charging & Solar Monitor
        </span>
        
        <div style="margin-top: 1.5rem; display: flex; flex-direction: column; gap: 1.5rem;">
            <!-- Status Banner Message -->
            <div class="active-state-banner {{if .SmartModeEnabled}}charging{{end}}" style="margin-bottom: 0;">
                <div class="state-info">
                    <span class="state-label">Automation Status</span>
                    <span class="state-value" style="font-size: 1.05rem;">{{.SmartStatusMsg}}</span>
                </div>
            </div>

            <!-- Forecasted Charging Start -->
            {{if .SmartModeEnabled}}
            <div style="display: flex; align-items: center; gap: 0.75rem; padding: 0.85rem 1.15rem; background: linear-gradient(135deg, rgba(59,130,246,0.08) 0%, rgba(16,185,129,0.08) 100%); border: 1px solid rgba(59,130,246,0.15); border-radius: 12px;">
                <div style="width: 36px; height: 36px; border-radius: 10px; background: rgba(59,130,246,0.12); display: flex; align-items: center; justify-content: center; flex-shrink: 0;">
                    <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="var(--color-primary)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>
                    </svg>
                </div>
                <div style="display: flex; flex-direction: column; gap: 0.1rem;">
                    <span style="font-size: 0.7rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--text-secondary);">Forecasted Charging Start</span>
                    <span style="font-size: 1.1rem; font-weight: 700; background: linear-gradient(to right, var(--color-primary), var(--color-success)); -webkit-background-clip: text; -webkit-text-fill-color: transparent;">{{.ForecastedStart}}</span>
                </div>
            </div>
            {{end}}

            <!-- Solar Forecast Bar Chart -->
            {{if .SolarForecast}}
            <div style="margin-top: 0.25rem;">
                <span class="state-label" style="display: flex; align-items: center; gap: 0.35rem; margin-bottom: 0.65rem;">
                    <svg xmlns="http://www.w3.org/2000/svg" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>
                    Solar Radiation Forecast (Hourly)
                </span>
                <div style="display: flex; align-items: flex-end; gap: 3px; height: 100px; padding: 0 0.25rem;">
                    {{range $f := .SolarForecast}}
                    <div style="flex: 1; display: flex; flex-direction: column; align-items: center; height: 100%; justify-content: flex-end;" title="{{$f.HourLabel}} — {{printf "%.0f" $f.PredictedPV}}W PV, {{printf "%.0f" $f.PredictedSurplus}}W surplus, {{printf "%.0f" $f.CloudCover}}% clouds">
                        <div style="
                            width: 100%;
                            height: {{printf "%.0f" $f.BarHeight}}%;
                            min-height: 2px;
                            border-radius: 4px 4px 0 0;
                            transition: height 0.5s ease;
                            {{if $f.MeetsThreshold}}
                            background: linear-gradient(to top, rgba(16,185,129,0.6), rgba(16,185,129,0.9));
                            box-shadow: 0 0 8px rgba(16,185,129,0.2);
                            {{else}}
                            background: linear-gradient(to top, rgba(245,158,11,0.25), rgba(245,158,11,0.5));
                            {{end}}
                            {{if $f.IsCurrent}}
                            border: 2px solid var(--color-primary);
                            box-shadow: 0 0 10px rgba(59,130,246,0.3);
                            {{end}}
                        "></div>
                    </div>
                    {{end}}
                </div>
                <!-- X-axis labels -->
                <div style="display: flex; gap: 3px; padding: 0.3rem 0.25rem 0 0.25rem;">
                    {{range $f := .SolarForecast}}
                    <div style="flex: 1; text-align: center; font-size: 0.65rem; font-weight: 600; color: {{if $f.IsCurrent}}var(--color-primary){{else}}var(--text-secondary){{end}}; white-space: nowrap;">
                        {{printf "%d" $f.Hour}}h
                    </div>
                    {{end}}
                </div>
                <!-- Legend -->
                <div style="display: flex; align-items: center; gap: 1rem; margin-top: 0.5rem; padding-left: 0.25rem;">
                    <div style="display: flex; align-items: center; gap: 0.3rem;">
                        <div style="width: 10px; height: 10px; border-radius: 2px; background: rgba(16,185,129,0.8);"></div>
                        <span style="font-size: 0.65rem; color: var(--text-secondary);">Surplus OK</span>
                    </div>
                    <div style="display: flex; align-items: center; gap: 0.3rem;">
                        <div style="width: 10px; height: 10px; border-radius: 2px; background: rgba(245,158,11,0.45);"></div>
                        <span style="font-size: 0.65rem; color: var(--text-secondary);">Below threshold</span>
                    </div>
                    <div style="display: flex; align-items: center; gap: 0.3rem;">
                        <div style="width: 10px; height: 10px; border-radius: 2px; border: 2px solid var(--color-primary); box-sizing: border-box;"></div>
                        <span style="font-size: 0.65rem; color: var(--text-secondary);">Now</span>
                    </div>
                </div>
            </div>
            {{end}}

            <!-- Grid of Solar Metrics -->
            <div class="solar-metrics-grid">
                <!-- Solar Generation -->
                <div class="phase-indicator" style="background-color: var(--input-bg);">
                    <div class="phase-name" style="color: var(--color-warning); display: flex; align-items: center; gap: 0.35rem; justify-content: center;">
                        <svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>
                        Solar Generation
                    </div>
                    <div class="phase-val" style="font-size: 1.35rem;">{{printf "%.2f" .SolarP_PV}} <span style="font-size: 0.85rem; font-weight: 500; color: var(--text-secondary);">kW</span></div>
                </div>
                <!-- Total Load -->
                <div class="phase-indicator" style="background-color: var(--input-bg);">
                    <div class="phase-name" style="color: var(--color-primary); display: flex; align-items: center; gap: 0.35rem; justify-content: center;">
                        <svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><polyline points="9 22 9 12 15 12 15 22"/></svg>
                        Home Demand
                    </div>
                    <div class="phase-val" style="font-size: 1.35rem;">{{printf "%.2f" .SolarP_Load}} <span style="font-size: 0.85rem; font-weight: 500; color: var(--text-secondary);">kW</span></div>
                </div>
                <!-- Grid Flow -->
                <div class="phase-indicator" style="background-color: var(--input-bg);">
                    <div class="phase-name" style="color: {{if eq .SolarGridClass "export"}}var(--color-success){{else}}var(--color-warning){{end}}; display: flex; align-items: center; gap: 0.35rem; justify-content: center;">
                        <svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v8"/><path d="M18 12V8H6v4a4 4 0 0 0 4 4h4a4 4 0 0 0 4-4Z"/><path d="M12 16v6"/></svg>
                        {{.SolarGridLabel}}
                    </div>
                    <div class="phase-val" style="font-size: 1.35rem; color: {{if eq .SolarGridClass "export"}}var(--color-success){{else}}inherit{{end}};">
                        {{printf "%.2f" .SolarGridValue}} <span style="font-size: 0.85rem; font-weight: 500; color: var(--text-secondary);">kW</span>
                    </div>
                </div>
                <!-- Battery SOC -->
                <div class="phase-indicator" style="background-color: var(--input-bg);">
                    <div class="phase-name" style="display: flex; align-items: center; gap: 0.35rem; justify-content: center;">
                        <svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="16" height="10" x="2" y="7" rx="2" ry="2"/><line x1="22" y1="11" x2="22" y2="13"/></svg>
                        Battery Storage
                    </div>
                    <div class="phase-val" style="font-size: 1.35rem;">
                        {{printf "%.0f" .SolarSOC}}% 
                        <span style="font-size: 0.75rem; font-weight: 500; color: var(--text-secondary); margin-left: 0.15rem;">
                            ({{printf "%.2f" .SolarP_Batt}} kW)
                        </span>
                    </div>
                </div>
            </div>
            
            <!-- Bottom sub-row: Log window -->
            <div>
                <span class="state-label" style="display: block; margin-bottom: 0.5rem;">Activity Log (Live)</span>
                <div style="background-color: var(--log-bg); border: 1px solid var(--border-color); border-radius: 10px; padding: 1rem; height: 160px; overflow-y: auto; font-family: monospace; font-size: 0.825rem; line-height: 1.4; display: flex; flex-direction: column-reverse; gap: 0.25rem; color: var(--text-secondary);">
                    {{if .SolarLogs}}
                        {{range $log := .SolarLogs}}
                            <div style="white-space: pre-wrap; word-break: break-all; border-bottom: 1px solid rgba(255,255,255,0.02); padding-bottom: 0.25rem;">{{$log}}</div>
                        {{end}}
                    {{else}}
                        <div style="text-align: center; color: rgba(255,255,255,0.2); padding-top: 2.5rem;">No solar automation events logged yet.</div>
                    {{end}}
                </div>
            </div>
            <!-- Telegram Notification Status -->
            <div style="margin-top: 0.75rem; display: flex; align-items: center; justify-content: space-between; padding: 0.75rem 1rem; background: var(--input-bg); border: 1px solid var(--border-color); border-radius: 10px;">
                <div style="display: flex; align-items: center; gap: 0.5rem;">
                    <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="{{if .TelegramConfigured}}var(--color-success){{else}}var(--text-secondary){{end}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>
                    </svg>
                    <span style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary);">Telegram:</span>
                    <span style="font-size: 0.8rem; font-weight: 500; color: {{if .TelegramConfigured}}var(--color-success){{else}}var(--text-secondary){{end}};">{{.TelegramStatus}}</span>
                </div>
                <a href="/settings/telegram" style="font-size: 0.75rem; color: var(--color-primary); text-decoration: none; font-weight: 600;">Settings →</a>
            </div>
        </div>
    </div>

    <!-- Card 1: Emergency Stop -->
    <div class="card card-medium" style="position: relative;">
        {{if not .VehicleConnected}}
        <div class="card-overlay">
            <svg class="overlay-icon" style="color: var(--color-danger); animation: none;" xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/>
            </svg>
            <p style="color: var(--color-danger);">Vehicle Disconnected</p>
            <span style="font-size: 0.8rem; color: var(--text-secondary); margin-top: -0.25rem;">Plug in your vehicle to enable controls</span>
        </div>
        {{else if .SmartModeEnabled}}
        <div class="card-overlay">
            <svg class="overlay-icon" xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>
            </svg>
            <p>Automated by Smart Mode</p>
            <button hx-post="/control/smart-mode?value=false" hx-target="#dashboard-container" class="overlay-action-btn">Switch to Manual Mode</button>
        </div>
        {{end}}
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect width="18" height="18" x="3" y="3" rx="2" ry="2"/>
                <path d="M12 2v20"/>
                <path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>
            </svg>
            Charging Control
        </span>
        <div style="margin-top: 1.5rem; display: flex; flex-direction: column; gap: 1rem;">
            {{if .Switch}}
            <p style="font-size: 1rem; color: var(--color-success); font-weight: 600; margin: 0.5rem 0; text-align: center; display: flex; align-items: center; justify-content: center; gap: 0.35rem;">
                <span style="display: inline-block; width: 8px; height: 8px; border-radius: 50%; background-color: var(--color-success); animation: pulse 1.5s infinite ease-in-out;"></span>
                Charging Active
            </p>
            <p style="font-size: 0.8rem; color: var(--text-secondary); margin: 0; text-align: center;">
                Charging at {{.AmperageLimit}} A &bull; {{printf "%.2f" .Power}} kW
            </p>
            {{else}}
            <button hx-post="/control/switch?value=true" 
                    hx-target="#dashboard-container" 
                    hx-indicator="#power-spinner"
                    {{if .SmartModeEnabled}}disabled{{end}}
                    class="power-btn on">
                <span id="power-spinner" class="htmx-indicator spinner" style="margin-right: 0.5rem;">&#9696;</span>
                Start Charge
            </button>
            <p style="font-size: 0.8rem; color: var(--text-secondary); margin: 0; text-align: center;">
                Ready to charge &bull; Limit: {{.AmperageLimit}} A
            </p>
            {{end}}
        </div>
    </div>

    <!-- Card 2: Charging Configuration (Current & Timers) -->
    <div class="card card-medium" style="position: relative;">
        {{if not .VehicleConnected}}
        <div class="card-overlay">
            <svg class="overlay-icon" style="color: var(--color-danger); animation: none;" xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/>
            </svg>
            <p style="color: var(--color-danger);">Vehicle Disconnected</p>
            <span style="font-size: 0.8rem; color: var(--text-secondary); margin-top: -0.25rem;">Plug in your vehicle to configure settings</span>
        </div>
        {{else if .SmartModeEnabled}}
        <div class="card-overlay">
            <svg class="overlay-icon" xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>
            </svg>
            <p>Automated by Smart Mode</p>
            <button hx-post="/control/smart-mode?value=false" hx-target="#dashboard-container" class="overlay-action-btn">Switch to Manual Mode</button>
        </div>
        {{end}}
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/>
                <polyline points="12 6 12 12 16 14"/>
            </svg>
            Charging Settings
        </span>
        <div style="margin-top: 1.25rem; display: flex; flex-direction: column; gap: 1rem;">
            <!-- Current limit range slider -->
            <div class="slider-container">
                <div class="slider-header">
                    <span>Current Limit (Set16A)</span>
                    <span style="font-weight: 700; color: var(--color-primary);">{{if .SmartModeEnabled}}Auto ({{.AmperageLimit}} A){{else}}{{.AmperageLimit}} A{{end}}</span>
                </div>
                <input type="range" name="value" min="6" max="16" step="1" 
                       value="{{.AmperageLimit}}" 
                       hx-post="/control/amperage" 
                       hx-trigger="change" 
                       hx-target="#dashboard-container"
                       {{if .SmartModeEnabled}}disabled{{end}}
                       class="slider-input">
            </div>

            <!-- SetDelayTime: delay start timer -->
            <div>
                <span class="state-label" style="display: block; margin-bottom: 0.35rem;">Delay Start timer (SetDelayTime)</span>
                <select name="value" 
                        hx-post="/control/delay" 
                        hx-target="#dashboard-container" 
                        {{if .SmartModeEnabled}}disabled{{end}}
                        class="select-dropdown"
                        style="background-color: var(--input-bg);">
                    <option value="0" {{if eq .DelayTime 0}}selected{{end}}>Start Immediately (0H)</option>
                    {{range $h := seq 1 24}}
                        <option value="{{$h}}" {{if eq $.DelayTime $h}}selected{{end}}>Delay Start: {{$h}} Hour{{if gt $h 1}}s{{end}} ({{$h}}H)</option>
                    {{end}}
                </select>
            </div>

            <!-- SetDefineTime: max charge time duration -->
            <div>
                <span class="state-label" style="display: block; margin-bottom: 0.35rem;">Max Charge Duration (SetDefineTime)</span>
                <select name="value" 
                        hx-post="/control/chargetime" 
                        hx-target="#dashboard-container" 
                        {{if .SmartModeEnabled}}disabled{{end}}
                        class="select-dropdown"
                        style="background-color: var(--input-bg);">
                    <option value="0" {{if eq .ChargeTime 0}}selected{{end}}>No Time Limit (0H)</option>
                    {{range $h := seq 1 24}}
                        <option value="{{$h}}" {{if eq $.ChargeTime $h}}selected{{end}}>Limit to {{$h}} Hour{{if gt $h 1}}s{{end}} ({{$h}}H)</option>
                    {{end}}
                </select>
            </div>
        </div>
    </div>

    <!-- Power Consumption Card -->
    <div class="card card-medium">
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M13 2L3 14h9l-1 8 10-10h-9l1-8z"/>
            </svg>
            Charging Power
        </span>
        <div class="card-value">
            {{printf "%.2f" .Power}} <span class="card-unit">kW</span>
        </div>
        <div class="card-subtitle">
            <span>Session: {{printf "%.2f" .SessionEnergy}} kWh</span>
        </div>
    </div>

    <!-- Temperature Metrics Card -->
    <div class="card card-medium">
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M14 14.76V3.5a2.5 2.5 0 0 0-5 0v11.26a4.5 4.5 0 1 0 5 0z"/>
            </svg>
            Device Temperature
        </span>
        <div class="card-value">
            {{printf "%.1f" .Temperature}} <span class="card-unit">°C</span>
        </div>
        <div class="temp-bar-container">
            <div class="temp-bar-fill" style="width: {{printf "%.0f" (percentage .Temperature)}}%;"></div>
        </div>
        <div class="card-subtitle" style="justify-content: space-between;">
            <span>Safe Operating Zone</span>
            <span>Max 85°C</span>
        </div>
    </div>

    <!-- Electrical Metrics Card -->
    <div class="card card-full">
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <line x1="18" y1="20" x2="18" y2="10"/>
                <line x1="12" y1="20" x2="12" y2="4"/>
                <line x1="6" y1="20" x2="6" y2="14"/>
            </svg>
            Electrical Phase Properties ({{.PhaseFlag}})
        </span>
        
        <div class="phase-grid">
            <div class="phase-indicator">
                <div class="phase-name">Voltage A</div>
                <div class="phase-val">{{.VoltageA}} V</div>
            </div>
            <div class="phase-indicator">
                <div class="phase-name">Voltage B</div>
                <div class="phase-val">{{.VoltageB}} V</div>
            </div>
            <div class="phase-indicator">
                <div class="phase-name">Voltage C</div>
                <div class="phase-val">{{.VoltageC}} V</div>
            </div>
        </div>

        <div class="phase-grid" style="margin-top: 0.75rem;">
            <div class="phase-indicator">
                <div class="phase-name">Current A</div>
                <div class="phase-val">{{.CurrentA}} A</div>
            </div>
            <div class="phase-indicator">
                <div class="phase-name">Current B</div>
                <div class="phase-val">{{.CurrentB}} A</div>
            </div>
            <div class="phase-indicator">
                <div class="phase-name">Current C</div>
                <div class="phase-val">{{.CurrentC}} A</div>
            </div>
        </div>
    </div>

    <!-- History Chart Card -->
    <div class="card card-full">
        <span class="card-title">
            <svg class="card-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M3 3v18h18"/>
                <path d="m19 9-5 5-4-4-3 3"/>
            </svg>
            System History (Last 7 Days)
        </span>
        <div style="margin-top: 1.5rem; position: relative; height: 350px; width: 100%;">
            <canvas id="historyChart"></canvas>
        </div>
        <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
        <script>
            (function() {
                if (window.historyChartInstance) {
                    window.hiddenDatasets = window.historyChartInstance.data.datasets.map((ds, idx) => {
                        return !window.historyChartInstance.isDatasetVisible(idx);
                    });
                    window.historyChartInstance.destroy();
                }
                
                fetch('/api/history')
                    .then(response => response.json())
                    .then(data => {
                        const canvas = document.getElementById('historyChart');
                        if (!canvas) return;
                        const ctx = canvas.getContext('2d');
                        if (!ctx) return;

                        // Check if dark/light mode is active to style the chart
                        const isLight = document.documentElement.classList.contains('light');
                        const textColor = isLight ? '#4b5563' : '#9ca3af';
                        const gridColor = isLight ? 'rgba(0, 0, 0, 0.05)' : 'rgba(255, 255, 255, 0.05)';

                        const labels = data.map(e => {
                            const date = new Date(e.timestamp);
                            return date.toLocaleDateString(undefined, {month: 'short', day: 'numeric'}) + ' ' + 
                                   date.toLocaleTimeString(undefined, {hour: '2-digit', minute: '2-digit'});
                        });

                        // Convert values (originally Watts) to kW for cleaner charts
                        const pPV = data.map(e => e.p_pv / 1000.0);
                        const pLoad = data.map(e => Math.abs(e.p_load) / 1000.0);
                        const pBatt = data.map(e => e.p_batt / 1000.0);
                        const soc = data.map(e => e.soc);
                        const carPower = data.map(e => e.car_power / 1000.0);

                        const isHidden = (idx) => {
                            return window.hiddenDatasets && window.hiddenDatasets[idx];
                        };

                        window.historyChartInstance = new Chart(ctx, {
                            type: 'line',
                            data: {
                                labels: labels,
                                datasets: [
                                    {
                                        label: 'Solar Generation (kW)',
                                        data: pPV,
                                        borderColor: '#10b981',
                                        backgroundColor: 'rgba(16, 185, 129, 0.05)',
                                        fill: true,
                                        borderWidth: 2,
                                        pointRadius: 0,
                                        yAxisID: 'y',
                                        hidden: isHidden(0),
                                    },
                                    {
                                        label: 'Home Demand (kW)',
                                        data: pLoad,
                                        borderColor: '#ef4444',
                                        backgroundColor: 'rgba(239, 68, 68, 0.02)',
                                        fill: true,
                                        borderWidth: 2,
                                        pointRadius: 0,
                                        yAxisID: 'y',
                                        hidden: isHidden(1),
                                    },
                                    {
                                        label: 'Car Draw (kW)',
                                        data: carPower,
                                        borderColor: '#3b82f6',
                                        backgroundColor: 'rgba(59, 130, 246, 0.05)',
                                        fill: true,
                                        borderWidth: 2.5,
                                        pointRadius: 0,
                                        yAxisID: 'y',
                                        hidden: isHidden(2),
                                    },
                                    {
                                        label: 'Battery Power (kW)',
                                        data: pBatt,
                                        borderColor: '#f59e0b',
                                        borderWidth: 1.5,
                                        borderDash: [4, 4],
                                        pointRadius: 0,
                                        fill: false,
                                        yAxisID: 'y',
                                        hidden: isHidden(3),
                                    },
                                    {
                                        label: 'Battery SoC (%)',
                                        data: soc,
                                        borderColor: '#a855f7',
                                        borderWidth: 1.5,
                                        pointRadius: 0,
                                        fill: false,
                                        yAxisID: 'y1',
                                        hidden: isHidden(4),
                                    }
                                ]
                            },
                            options: {
                                responsive: true,
                                maintainAspectRatio: false,
                                interaction: {
                                    mode: 'index',
                                    intersect: false,
                                },
                                plugins: {
                                    legend: {
                                        labels: {
                                            color: textColor,
                                            font: {
                                                family: 'Outfit',
                                            }
                                        }
                                    },
                                    tooltip: {
                                        backgroundColor: isLight ? 'rgba(255, 255, 255, 0.95)' : 'rgba(17, 24, 39, 0.95)',
                                        titleColor: isLight ? '#111827' : '#f3f4f6',
                                        bodyColor: isLight ? '#374151' : '#9ca3af',
                                        borderColor: isLight ? 'rgba(0, 0, 0, 0.1)' : 'rgba(255, 255, 255, 0.1)',
                                        borderWidth: 1,
                                    }
                                },
                                scales: {
                                    x: {
                                        grid: {
                                            color: gridColor,
                                        },
                                        ticks: {
                                            color: textColor,
                                            font: { family: 'Outfit' },
                                            maxTicksLimit: 8,
                                        }
                                    },
                                    y: {
                                        position: 'left',
                                        title: {
                                            display: true,
                                            text: 'Power (kW)',
                                            color: textColor,
                                            font: { family: 'Outfit', weight: 'bold' }
                                        },
                                        grid: {
                                            color: gridColor,
                                        },
                                        ticks: {
                                            color: textColor,
                                            font: { family: 'Outfit' }
                                        }
                                    },
                                    y1: {
                                        position: 'right',
                                        title: {
                                            display: true,
                                            text: 'SoC (%)',
                                            color: textColor,
                                            font: { family: 'Outfit', weight: 'bold' }
                                        },
                                        grid: {
                                            drawOnChartArea: false,
                                        },
                                        ticks: {
                                            color: textColor,
                                            font: { family: 'Outfit' }
                                        },
                                        min: 0,
                                        max: 100,
                                    }
                                }
                            }
                        });
                    });
            })();
        </script>
    </div>
</div>

<div class="refresh-badge">
    <div class="pulse-dot"></div>
    <span id="countdown-text">Live updates in {{.RefreshInterval}}s</span>
</div>
<script>
    (function() {
        if (window.countdownInterval) {
            clearInterval(window.countdownInterval);
        }
        let timeLeft = {{.RefreshInterval}};
        const el = document.getElementById('countdown-text');
        if (!el) return;
        window.countdownInterval = setInterval(() => {
            timeLeft--;
            if (timeLeft <= 0) {
                el.innerText = 'Refreshing...';
                clearInterval(window.countdownInterval);
            } else {
                el.innerText = 'Live updates in ' + timeLeft + 's';
            }
        }, 1000);
    })();
</script>
`

// TelegramSettingsData holds the data for the Telegram settings page.
type TelegramSettingsData struct {
	BotToken    string
	BotName     string
	ChatEntries []ChatEntry
	IsConnected bool
}

// TelegramSettingsTemplate is the full settings page for Telegram bot configuration.
const TelegramSettingsTemplate = `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Telegram Settings — Wallbox Controller</title>
    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
    <link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;500;600;700;800&display=swap" rel="stylesheet">
    <script>
        (function() {
            const stored = localStorage.getItem('color-scheme');
            const systemDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
            const root = document.documentElement;
            if (stored === 'light' || (!stored && !systemDark)) {
                root.classList.add('light');
            } else {
                root.classList.remove('light');
            }
        })();
    </script>
    <style>
        :root {
            --color-primary: #3b82f6;
            --color-success: #10b981;
            --color-warning: #f59e0b;
            --color-danger: #ef4444;
            --bg-color: #0b0f19;
            --card-bg: rgba(17, 24, 39, 0.7);
            --border-color: rgba(255, 255, 255, 0.08);
            --text-primary: #f3f4f6;
            --text-secondary: #9ca3af;
            --glow-color: rgba(59, 130, 246, 0.15);
            --input-bg: rgba(255, 255, 255, 0.05);
            color-scheme: dark;
        }
        .light {
            --bg-color: #f3f4f6;
            --card-bg: rgba(255, 255, 255, 0.85);
            --border-color: rgba(0, 0, 0, 0.08);
            --text-primary: #111827;
            --text-secondary: #4b5563;
            --glow-color: rgba(59, 130, 246, 0.08);
            --input-bg: rgba(0, 0, 0, 0.04);
            color-scheme: light;
        }
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body {
            font-family: 'Outfit', sans-serif;
            background-color: var(--bg-color);
            color: var(--text-primary);
            min-height: 100vh;
            display: flex;
            flex-direction: column;
            background-image:
                radial-gradient(circle at 10% 20%, rgba(59, 130, 246, 0.05) 0%, transparent 40%),
                radial-gradient(circle at 90% 80%, rgba(16, 185, 129, 0.05) 0%, transparent 40%);
            background-attachment: fixed;
        }
        header {
            padding: 2rem 1.5rem;
            max-width: 900px;
            width: 100%;
            margin: 0 auto;
            display: flex;
            justify-content: space-between;
            align-items: center;
            border-bottom: 1px solid var(--border-color);
        }
        .logo-container { display: flex; align-items: center; gap: 0.75rem; }
        .logo-icon { color: var(--color-primary); }
        h1 {
            font-size: 1.5rem;
            font-weight: 700;
            letter-spacing: -0.025em;
            background: linear-gradient(to right, var(--text-primary), var(--text-secondary));
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
        }
        main {
            flex: 1;
            max-width: 900px;
            width: 100%;
            margin: 0 auto;
            padding: 2rem 1.5rem;
        }
        .card {
            background: var(--card-bg);
            border: 1px solid var(--border-color);
            border-radius: 16px;
            padding: 1.5rem;
            backdrop-filter: blur(12px);
            margin-bottom: 1.5rem;
        }
        .card-title {
            font-size: 0.875rem;
            font-weight: 600;
            text-transform: uppercase;
            letter-spacing: 0.05em;
            color: var(--text-secondary);
            display: flex;
            align-items: center;
            gap: 0.5rem;
            margin-bottom: 1.25rem;
        }
        .form-group {
            display: flex;
            flex-direction: column;
            gap: 0.5rem;
            margin-bottom: 1.25rem;
        }
        .form-label {
            font-size: 0.8rem;
            font-weight: 600;
            text-transform: uppercase;
            letter-spacing: 0.05em;
            color: var(--text-secondary);
        }
        .form-input {
            width: 100%;
            background-color: var(--input-bg);
            border: 1px solid var(--border-color);
            color: var(--text-primary);
            font-family: inherit;
            padding: 0.75rem 1rem;
            border-radius: 10px;
            font-size: 0.95rem;
            outline: none;
            transition: border-color 0.2s;
        }
        .form-input:focus {
            border-color: var(--color-primary);
            box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.1);
        }
        .form-input::placeholder { color: var(--text-secondary); opacity: 0.5; }
        .btn {
            display: inline-flex;
            align-items: center;
            justify-content: center;
            gap: 0.5rem;
            padding: 0.65rem 1.25rem;
            font-family: inherit;
            font-size: 0.9rem;
            font-weight: 600;
            border-radius: 10px;
            border: none;
            cursor: pointer;
            transition: all 0.2s ease;
            text-decoration: none;
        }
        .btn-primary {
            background: linear-gradient(135deg, var(--color-primary) 0%, #1d4ed8 100%);
            color: #ffffff;
            box-shadow: 0 4px 12px rgba(59, 130, 246, 0.3);
        }
        .btn-primary:hover {
            transform: translateY(-1px);
            box-shadow: 0 6px 16px rgba(59, 130, 246, 0.4);
        }
        .btn-success {
            background: linear-gradient(135deg, var(--color-success) 0%, #059669 100%);
            color: #ffffff;
            box-shadow: 0 4px 12px rgba(16, 185, 129, 0.3);
        }
        .btn-success:hover {
            transform: translateY(-1px);
        }
        .btn-danger {
            background: rgba(239, 68, 68, 0.1);
            color: var(--color-danger);
            border: 1px solid rgba(239, 68, 68, 0.2);
        }
        .btn-danger:hover {
            background: rgba(239, 68, 68, 0.2);
        }
        .btn-outline {
            background: var(--input-bg);
            color: var(--text-primary);
            border: 1px solid var(--border-color);
        }
        .btn-outline:hover {
            border-color: var(--color-primary);
            box-shadow: 0 0 10px var(--glow-color);
        }
        .btn-sm {
            padding: 0.45rem 0.85rem;
            font-size: 0.8rem;
        }
        .status-pill {
            display: inline-flex;
            align-items: center;
            gap: 0.375rem;
            padding: 0.35rem 0.75rem;
            border-radius: 9999px;
            font-size: 0.8rem;
            font-weight: 600;
        }
        .status-pill.connected {
            background: rgba(16, 185, 129, 0.1);
            color: var(--color-success);
            border: 1px solid rgba(16, 185, 129, 0.2);
        }
        .status-pill.disconnected {
            background: rgba(245, 158, 11, 0.1);
            color: var(--color-warning);
            border: 1px solid rgba(245, 158, 11, 0.2);
        }
        .chat-entry {
            display: flex;
            align-items: center;
            justify-content: space-between;
            padding: 0.85rem 1rem;
            background: var(--input-bg);
            border: 1px solid var(--border-color);
            border-radius: 10px;
            margin-bottom: 0.5rem;
            transition: border-color 0.2s;
        }
        .chat-entry:hover {
            border-color: rgba(59, 130, 246, 0.2);
        }
        .chat-info {
            display: flex;
            flex-direction: column;
            gap: 0.15rem;
        }
        .chat-name {
            font-weight: 600;
            font-size: 0.95rem;
        }
        .chat-id {
            font-size: 0.8rem;
            color: var(--text-secondary);
            font-family: monospace;
        }
        .chat-actions {
            display: flex;
            align-items: center;
            gap: 0.5rem;
        }
        .help-box {
            background: rgba(59, 130, 246, 0.05);
            border: 1px solid rgba(59, 130, 246, 0.15);
            border-radius: 12px;
            padding: 1.25rem;
            margin-top: 1rem;
        }
        .help-box h3 {
            font-size: 0.9rem;
            font-weight: 700;
            margin-bottom: 0.75rem;
            color: var(--color-primary);
        }
        .help-box ol {
            padding-left: 1.25rem;
            font-size: 0.85rem;
            line-height: 1.8;
            color: var(--text-secondary);
        }
        .help-box code {
            background: var(--input-bg);
            padding: 0.15rem 0.4rem;
            border-radius: 4px;
            font-size: 0.8rem;
        }
        .back-link {
            display: inline-flex;
            align-items: center;
            gap: 0.4rem;
            color: var(--text-secondary);
            text-decoration: none;
            font-size: 0.9rem;
            font-weight: 500;
            transition: color 0.2s;
        }
        .back-link:hover { color: var(--color-primary); }
        .inline-form {
            display: flex;
            gap: 0.75rem;
            align-items: flex-end;
        }
        .inline-form .form-group { flex: 1; margin-bottom: 0; }
        @media (max-width: 600px) {
            header { padding: 1.25rem 1rem; }
            h1 { font-size: 1.15rem; }
            main { padding: 1.25rem 0.75rem; }
            .inline-form { flex-direction: column; align-items: stretch; }
        }
    </style>
</head>
<body>
    <header>
        <div class="logo-container">
            <svg class="logo-icon" xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>
            </svg>
            <h1>Telegram Settings</h1>
        </div>
        <div>
            {{if .IsConnected}}
            <span class="status-pill connected">
                <svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 24 24" fill="currentColor"><circle cx="12" cy="12" r="6"/></svg>
                @{{.BotName}}
            </span>
            {{else}}
            <span class="status-pill disconnected">
                <svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 24 24" fill="currentColor"><circle cx="12" cy="12" r="6"/></svg>
                Not connected
            </span>
            {{end}}
        </div>
    </header>

    <main>
        <a href="/" class="back-link" style="margin-bottom: 1.5rem; display: inline-flex;">
            <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="m15 18-6-6 6-6"/>
            </svg>
            Back to Dashboard
        </a>

        <!-- Bot Token Card -->
        <div class="card">
            <div class="card-title">
                <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--color-primary)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>
                </svg>
                Bot Token
            </div>

            <form method="POST" action="/settings/telegram/save-token">
                <div class="form-group">
                    <label class="form-label">Telegram Bot API Token</label>
                    <input type="password" name="bot_token" class="form-input"
                           value="{{.BotToken}}"
                           placeholder="123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11">
                </div>
                <button type="submit" class="btn btn-primary">
                    <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>
                    </svg>
                    Save &amp; Connect
                </button>
            </form>

            <div class="help-box">
                <h3>How to get a Bot Token</h3>
                <ol>
                    <li>Open Telegram and search for <strong>@BotFather</strong></li>
                    <li>Send <code>/newbot</code> and follow the prompts</li>
                    <li>Copy the API token and paste it above</li>
                    <li>Start a chat with your new bot (tap "Start")</li>
                </ol>
            </div>
        </div>

        <!-- Notification Recipients Card -->
        <div class="card">
            <div class="card-title">
                <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--color-success)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><line x1="19" y1="8" x2="19" y2="14"/><line x1="22" y1="11" x2="16" y2="11"/>
                </svg>
                Notification Recipients ({{len .ChatEntries}})
            </div>

            {{if .ChatEntries}}
            <div style="margin-bottom: 1.25rem;">
                {{range .ChatEntries}}
                <div class="chat-entry">
                    <div class="chat-info">
                        <span class="chat-name">{{.Name}}</span>
                        <span class="chat-id">ID: {{.ChatID}} · Added: {{.AddedAt}}</span>
                    </div>
                    <div class="chat-actions">
                        <form method="POST" action="/settings/telegram/test?id={{.ChatID}}" style="display:inline;">
                            <button type="submit" class="btn btn-outline btn-sm">Test</button>
                        </form>
                        <form method="POST" action="/settings/telegram/remove-chat?id={{.ChatID}}" style="display:inline;"
                              onsubmit="return confirm('Remove this user from notifications?')">
                            <button type="submit" class="btn btn-danger btn-sm">Remove</button>
                        </form>
                    </div>
                </div>
                {{end}}
            </div>
            {{else}}
            <div style="text-align: center; padding: 2rem 1rem; color: var(--text-secondary); font-size: 0.9rem;">
                <svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" style="margin-bottom: 0.75rem; opacity: 0.4;">
                    <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/>
                </svg>
                <p>No recipients registered yet.</p>
                <p style="font-size: 0.8rem; margin-top: 0.5rem;">Users can self-register by sending <code>/start</code> to your bot, or add them manually below.</p>
            </div>
            {{end}}

            <div style="border-top: 1px solid var(--border-color); padding-top: 1.25rem;">
                <span class="form-label" style="display: block; margin-bottom: 0.75rem;">Add Recipient Manually</span>
                <form method="POST" action="/settings/telegram/add-chat" class="inline-form">
                    <div class="form-group">
                        <label class="form-label">Chat ID</label>
                        <input type="text" name="chat_id" class="form-input" placeholder="123456789" required>
                    </div>
                    <div class="form-group">
                        <label class="form-label">Name (optional)</label>
                        <input type="text" name="name" class="form-input" placeholder="e.g. Fred">
                    </div>
                    <button type="submit" class="btn btn-success" style="height: 44px; white-space: nowrap;">+ Add</button>
                </form>
            </div>

            <div class="help-box">
                <h3>Easy Self-Registration</h3>
                <ol>
                    <li>Share your bot link with family members</li>
                    <li>They open the bot in Telegram and tap <strong>Start</strong></li>
                    <li>The bot auto-registers them — no Chat ID needed!</li>
                </ol>
                <p style="font-size: 0.8rem; color: var(--text-secondary); margin-top: 0.5rem;">They can also send <code>/status</code> to check the charger status anytime.</p>
            </div>
        </div>
    </main>
</body>
</html>
`

// ParseAndRender compiles the HTML template and writes the rendered HTML to the writer.
func ParseAndRender(w io.Writer, tmplStr string, data interface{}) error {
	funcs := template.FuncMap{
		"percentage": func(temp float64) float64 {
			// Maps temperature from 0°C - 80°C to percentage 0% - 100%
			if temp < 0 {
				return 0
			}
			if temp > 80 {
				return 100
			}
			return (temp / 80.0) * 100
		},
		"seq": func(start, end int) []int {
			var res []int
			for i := start; i <= end; i++ {
				res = append(res, i)
			}
			return res
		},
	}
	tmpl, err := template.New("tmpl").Funcs(funcs).Parse(tmplStr)
	if err != nil {
		return err
	}
	return tmpl.Execute(w, data)
}
