<?php
declare(strict_types=1);

function fb_fix(?string $str): string {
    if ($str === null || $str === '') {
        return '';
    }
    return preg_replace_callback('/[\x{0080}-\x{00ff}]/u', static fn(array $m) => chr(mb_ord($m[0], 'UTF-8')), $str);
}

function message_month_key(array $msg): string {
	return date('Y-m', (int)(($msg['timestamp_ms'] ?? 0) / 1000));
}

function list_months(array $messages): array {
	$months = [];
	foreach ($messages as $i => $msg) {
		$key = message_month_key($msg);
		$last = array_key_last($months);
		if ($last !== null && $months[$last]['key'] === $key) {
			$months[$last]['count']++;
			$months[$last]['end'] = $i;
		} else {
			$months[] = ['key' => $key, 'count' => 1, 'start' => $i, 'end' => $i];
		}
	}
	return $months;
}

function build_month_url(string $type, string $chat, int $context, string $month): string {
	return '?' . http_build_query([
		'type' => $type,
		'chat' => $chat,
		'context' => $context,
		'month' => $month,
	]);
}

// Juurkausta tuvastamine
$baseDir = 'your_facebook_activity/messages';
if (!is_dir($baseDir)) {
    $baseDir = (is_dir('e2ee_cutover') || is_dir('inbox')) ? '.' : $baseDir;
}

// 1. Sõnumitüüpide tuvastamine
$typePaths = glob("{$baseDir}/*", GLOB_ONLYDIR) ?: [];
$types = array_map('basename', $typePaths);

$selectedType = (string)($_GET['type'] ?? '');
if ($selectedType === '' || !in_array($selectedType, $types, true)) {
    $selectedType = in_array('e2ee_cutover', $types, true) ? 'e2ee_cutover' : ($types[0] ?? '');
}

// 2. Alamkaustade (vestluste) tuvastamine
$chatPaths = $selectedType !== '' ? (glob("{$baseDir}/{$selectedType}/*", GLOB_ONLYDIR) ?: []) : [];
$chats = [];
foreach ($chatPaths as $path) {
    $folder = basename($path);
    $label = trim(preg_replace('/[_\d]+/', ' ', $folder));
    $chats[$folder] = $label !== '' ? $label : $folder;
}

$selectedChat = (string)($_GET['chat'] ?? '');
if (!array_key_exists($selectedChat, $chats)) {
    $selectedChat = '';
}

$query   = trim((string)($_GET['q'] ?? ''));
$context = isset($_GET['context']) ? max(0, min(20, (int)$_GET['context'])) : 2;
$requestedMonth = (string)($_GET['month'] ?? '');

$ranges        = [];
$messages      = [];
$matchSet      = [];
$months        = [];
$selectedMonth = '';
$prevMonthUrl  = '';
$nextMonthUrl  = '';
$shownCount    = 0;
$totalMessages = 0;
$error         = null;
$savedNotice   = null;

// Vestluse töötlemine ja automaatne salvestamine
if ($selectedChat !== '') {
    $targetDir = "{$baseDir}/{$selectedType}/{$selectedChat}";
    $files = glob("{$targetDir}/message_*.json") ?: [];

    if (empty($files)) {
        $error = "Faili 'message_*.json' ei leitud kaustast: {$targetDir}";
    } else {
        $plainDir  = 'plaintext';
        $plainFile = "{$plainDir}/{$selectedType}_{$selectedChat}.txt";
        $needsPlain = !file_exists($plainFile);

        // Laadi sõnumid mällu
        foreach ($files as $file) {
            $raw = file_get_contents($file);
            $data = json_decode($raw, true);
            if (isset($data['messages']) && is_array($data['messages'])) {
                foreach ($data['messages'] as $m) {
                    $messages[] = $m;
                }
            }
        }
        usort($messages, static fn($a, $b) => ($a['timestamp_ms'] ?? 0) <=> ($b['timestamp_ms'] ?? 0));

        // Salvesta automaatselt ./plaintext kausta, kui fail puudub
        if ($needsPlain && !empty($messages)) {
            if (!is_dir($plainDir)) {
                mkdir($plainDir, 0777, true);
            }
            $plainBuffer = '';
            foreach ($messages as $m) {
                $sender = fb_fix($m['sender_name'] ?? 'Tundmatu');
                $date   = date('Y-m-d H:i:s', (int)(($m['timestamp_ms'] ?? 0) / 1000));
                
                $parts = [];
                if (!empty($m['content'])) {
                    $parts[] = fb_fix($m['content']);
                }
                if (!empty($m['photos'])) {
                    foreach ($m['photos'] as $p) {
                        $parts[] = "[Foto: " . ($p['uri'] ?? '') . "]";
                    }
                }
                if (!empty($m['videos'])) {
                    foreach ($m['videos'] as $v) {
                        $parts[] = "[Video: " . ($v['uri'] ?? '') . "]";
                    }
                }
                if (!empty($m['files'])) {
                    foreach ($m['files'] as $f) {
                        $parts[] = "[Fail: " . ($f['uri'] ?? '') . "]";
                    }
                }
                if (!empty($m['share']['link'])) {
                    $parts[] = "[Link: " . $m['share']['link'] . "]";
                }

                $text = str_replace(["\r\n", "\r", "\n"], ' ', implode(' ', $parts));
                $plainBuffer .= "{$sender}({$date}): {$text}\n";
            }
            file_put_contents($plainFile, $plainBuffer);
            $savedNotice = "Vestlus salvestati faili: {$plainFile}";
        }

        // Otsing
        if ($query !== '') {
            $total = count($messages);
            $matches = [];

            for ($i = 0; $i < $total; $i++) {
                $content = fb_fix($messages[$i]['content'] ?? '');
                $link = $messages[$i]['share']['link'] ?? '';

                if (
                    mb_stripos($content, $query) !== false ||
                    ($link && mb_stripos($link, $query) !== false)
                ) {
                    $matches[] = $i;
                }
            }

            if (empty($matches)) {
                $error = "Vasteid ei leitud päringule: " . htmlspecialchars($query);
            } else {
                $matchSet = array_flip($matches);
                foreach ($matches as $idx) {
                    $start = max(0, $idx - $context);
                    $end   = min($total - 1, $idx + $context);

                    if (!empty($ranges) && $start <= end($ranges)['end'] + 1) {
                        $ranges[array_key_last($ranges)]['end'] = max(end($ranges)['end'], $end);
                    } else {
                        $ranges[] = ['start' => $start, 'end' => $end];
                    }
                }
            }
        } elseif (!empty($messages)) {
            $months = list_months($messages);
            $selectedIdx = 0;
            foreach ($months as $idx => $monthInfo) {
                if ($monthInfo['key'] === $requestedMonth) {
                    $selectedIdx = $idx;
                    break;
                }
            }

            $current = $months[$selectedIdx];
            $selectedMonth = $current['key'];
            $shownCount = $current['count'];
            $totalMessages = count($messages);
            if ($selectedIdx > 0) {
                $prevMonthUrl = build_month_url($selectedType, $selectedChat, $context, $months[$selectedIdx - 1]['key']);
            }
            if ($selectedIdx < count($months) - 1) {
                $nextMonthUrl = build_month_url($selectedType, $selectedChat, $context, $months[$selectedIdx + 1]['key']);
            }
            $ranges[] = ['start' => $current['start'], 'end' => $current['end']];
        }
    }
} elseif ($query !== '') {
    $error = "Vali vestlus, millest otsida.";
}

function render_message_body(array $msg): string {
    $html = '';
    if (!empty($msg['content'])) {
        $html .= '<p class="text">' . nl2br(htmlspecialchars(fb_fix($msg['content']))) . '</p>';
    }
    if (!empty($msg['photos'])) {
        $html .= '<div class="media-grid">';
        foreach ($msg['photos'] as $p) {
            $src = htmlspecialchars($p['uri'] ?? '');
            $html .= "<a href=\"{$src}\" target=\"_blank\"><img src=\"{$src}\" loading=\"lazy\" alt=\"Foto\" /></a>";
        }
        $html .= '</div>';
    }
    if (!empty($msg['videos'])) {
        $html .= '<div class="media-grid">';
        foreach ($msg['videos'] as $v) {
            $src = htmlspecialchars($v['uri'] ?? '');
            $html .= "<video controls preload=\"metadata\"><source src=\"{$src}\"></video>";
        }
        $html .= '</div>';
    }
    if (!empty($msg['share']['link'])) {
        $link = htmlspecialchars($msg['share']['link']);
        $html .= "<p class=\"link\"><a href=\"{$link}\" target=\"_blank\" rel=\"noreferrer\">{$link}</a></p>";
    }
    return $html;
}
?>
<!DOCTYPE html>
<html lang="et">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>FB Sõnumite Otsing</title>
    <style>
        :root {
            --bg: #121214;
            --panel: #1e1e24;
            --input-bg: #0d0d0f;
            --border: #33333f;
            --text: #e1e1e6;
            --text-strong: #ffffff;
            --text-on-accent: #000000;
            --muted: #a8a8b3;
            --accent: #04d361;
            --highlight: #283e2e;
            --highlight-border: #04d361;
            --notice-bg: #173823;
            --alert-bg: #3f1e1e;
            --alert-border: #e53e3e;
            --alert-text: #feb2b2;
            --link: #61aeee;
        }
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body {
            font-family: system-ui, -apple-system, sans-serif;
            background: var(--bg);
            color: var(--text);
            padding: 1.5rem;
            line-height: 1.5;
        }
        .container { max-width: 960px; margin: 0 auto; }
        #search-form {
            display: grid;
            grid-template-columns: 1fr 1.5fr 1.5fr 80px auto;
            gap: 0.75rem;
            background: var(--panel);
            padding: 1rem;
            border-radius: 8px;
            border: 1px solid var(--border);
        }
        @media (max-width: 768px) {
            #search-form { grid-template-columns: 1fr; }
        }
        label { display: flex; flex-direction: column; font-size: 0.8rem; color: var(--muted); }
        input, select {
            margin-top: 0.25rem;
            padding: 0.5rem;
            border-radius: 4px;
            border: 1px solid var(--border);
            background: var(--input-bg);
            color: var(--text-strong);
            font-size: 0.95rem;
            width: 100%;
        }
        button {
            padding: 0.5rem 1.25rem;
            background: var(--accent);
            color: var(--text-on-accent);
            border: none;
            border-radius: 4px;
            font-weight: bold;
            cursor: pointer;
            align-self: flex-end;
            height: 38px;
        }
        button:hover { opacity: 0.9; }
        .notice {
            margin-top: 1rem;
            padding: 0.75rem 1rem;
            border-radius: 6px;
            background: var(--notice-bg);
            border: 1px solid var(--accent);
            color: var(--text);
            font-size: 0.9rem;
        }
        .alert {
            margin-top: 1rem;
            padding: 0.75rem 1rem;
            border-radius: 6px;
            background: var(--alert-bg);
            border: 1px solid var(--alert-border);
            color: var(--alert-text);
        }
        .results { margin-top: 1.5rem; }
        .results-summary { margin-bottom: 1rem; color: var(--muted); }
        .month-nav {
            display: flex;
            flex-wrap: wrap;
            justify-content: space-between;
            align-items: center;
            gap: 0.75rem;
            margin-bottom: 1rem;
            padding: 0.75rem 1rem;
            background: var(--panel);
            border: 1px solid var(--border);
            border-radius: 8px;
        }
        .month-summary { color: var(--muted); font-size: 0.9rem; }
        .month-summary strong { color: var(--text-strong); }
        .month-controls { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
        .month-form { display: inline-flex; }
        .month-form select { margin-top: 0; width: auto; min-width: 150px; }
        .month-btn {
            display: inline-flex;
            align-items: center;
            padding: 0.45rem 0.85rem;
            border-radius: 4px;
            border: 1px solid var(--border);
            background: var(--input-bg);
            color: var(--text);
            text-decoration: none;
            font-size: 0.85rem;
            white-space: nowrap;
        }
        .month-btn:hover { border-color: var(--accent); color: var(--text-strong); }
        .month-btn.disabled { opacity: 0.45; pointer-events: none; }
        .month-pager { display: flex; justify-content: space-between; gap: 0.75rem; margin-top: 1rem; }
        .range-group {
            background: var(--panel);
            border: 1px solid var(--border);
            border-radius: 8px;
            margin-bottom: 1.5rem;
            overflow: hidden;
        }
        .msg-row {
            padding: 0.75rem 1rem;
            border-bottom: 1px solid var(--border);
            display: flex;
            flex-direction: column;
            gap: 0.3rem;
        }
        .msg-row:last-child { border-bottom: none; }
        .msg-row.match {
            background: var(--highlight);
            border-left: 4px solid var(--highlight-border);
        }
        .meta {
            display: flex;
            gap: 0.75rem;
            font-size: 0.8rem;
            color: var(--muted);
        }
        .sender { font-weight: bold; color: var(--text-strong); }
        .match-badge { color: var(--accent); font-weight: bold; }
        .text { white-space: pre-wrap; word-break: break-word; }
        .media-grid img, .media-grid video {
            max-width: 280px;
            max-height: 200px;
            border-radius: 4px;
            margin-top: 0.4rem;
            display: block;
        }
        .link a { color: var(--link); text-decoration: none; word-break: break-all; }
        .link a:hover { text-decoration: underline; }
    </style>
</head>
<body>
<div class="container">
    <form id="search-form" method="GET" action="">
        <label>
            Tüüp
            <select name="type" onchange="this.form.chat.value=''; this.form.submit();">
                <?php foreach ($types as $type): ?>
                    <option value="<?= htmlspecialchars($type) ?>" <?= $type === $selectedType ? 'selected' : '' ?>>
                        <?= htmlspecialchars($type) ?>
                    </option>
                <?php endforeach; ?>
            </select>
        </label>

        <label>
            Vestlus
            <select name="chat" onchange="this.form.submit();">
                <option value="">-- Vali vestlus --</option>
                <?php foreach ($chats as $folder => $label): ?>
                    <option value="<?= htmlspecialchars($folder) ?>" <?= $folder === $selectedChat ? 'selected' : '' ?>>
                        <?= htmlspecialchars($label) ?>
                    </option>
                <?php endforeach; ?>
            </select>
        </label>

        <label>
            Otsisõna
            <input type="text" name="q" value="<?= htmlspecialchars($query) ?>" autofocus>
        </label>

        <label>
            Kontekst
            <input type="number" name="context" min="0" max="20" value="<?= $context ?>">
        </label>

        <button type="submit">Otsi</button>
    </form>

    <?php if ($savedNotice): ?>
        <div class="notice"><?= htmlspecialchars($savedNotice) ?></div>
    <?php endif; ?>

    <?php if ($error): ?>
        <div class="alert"><?= $error ?></div>
    <?php endif; ?>

    <?php if (!empty($ranges)): ?>
        <div class="results">
            <?php if ($query !== ''): ?>
                <p class="results-summary">
                    Leitud vasteid kokku: <strong><?= count($matchSet) ?></strong>
                </p>
            <?php elseif (!empty($months)): ?>
                <div class="month-nav">
                    <p class="month-summary">
                        Kuu: <strong><?= htmlspecialchars($selectedMonth) ?></strong> (<?= $shownCount ?> / <?= $totalMessages ?> sõnumit)
                    </p>
                    <div class="month-controls">
                        <?php if ($prevMonthUrl !== ''): ?>
                            <a class="month-btn" href="<?= htmlspecialchars($prevMonthUrl) ?>">← Eelmine kuu</a>
                        <?php else: ?>
                            <span class="month-btn disabled">← Eelmine kuu</span>
                        <?php endif; ?>
                        <form id="month-form" class="month-form" method="GET" action="">
                            <input type="hidden" name="type" value="<?= htmlspecialchars($selectedType) ?>">
                            <input type="hidden" name="chat" value="<?= htmlspecialchars($selectedChat) ?>">
                            <input type="hidden" name="context" value="<?= $context ?>">
                            <select id="month-select" name="month" aria-label="Vali kuu">
                                <?php foreach ($months as $monthInfo): ?>
                                    <option value="<?= htmlspecialchars($monthInfo['key']) ?>" <?= $monthInfo['key'] === $selectedMonth ? 'selected' : '' ?>>
                                        <?= htmlspecialchars($monthInfo['key']) ?> (<?= $monthInfo['count'] ?>)
                                    </option>
                                <?php endforeach; ?>
                            </select>
                        </form>
                        <?php if ($nextMonthUrl !== ''): ?>
                            <a class="month-btn" href="<?= htmlspecialchars($nextMonthUrl) ?>">Järgmine kuu →</a>
                        <?php else: ?>
                            <span class="month-btn disabled">Järgmine kuu →</span>
                        <?php endif; ?>
                    </div>
                </div>
            <?php endif; ?>
            <?php foreach ($ranges as $r): ?>
                <div class="range-group">
                    <?php for ($i = $r['start']; $i <= $r['end']; $i++): 
                        $msg = $messages[$i];
                        $isMatch = isset($matchSet[$i]);
                        $date = date('d.m.Y H:i:s', (int)(($msg['timestamp_ms'] ?? 0) / 1000));
                        $sender = fb_fix($msg['sender_name'] ?? 'Tundmatu');
                    ?>
                        <div class="msg-row <?= $isMatch ? 'match' : '' ?>">
                            <div class="meta">
                                <span class="sender"><?= htmlspecialchars($sender) ?></span>
                                <span class="date"><?= $date ?></span>
                                <?php if ($isMatch): ?>
                                    <span class="match-badge">[Vaste]</span>
                                <?php endif; ?>
                            </div>
                            <div class="body">
                                <?= render_message_body($msg) ?>
                            </div>
                        </div>
                    <?php endfor; ?>
                </div>
            <?php endforeach; ?>
            <?php if ($query === '' && !empty($months)): ?>
                <div class="month-pager">
                    <?php if ($prevMonthUrl !== ''): ?>
                        <a class="month-btn" href="<?= htmlspecialchars($prevMonthUrl) ?>">← Eelmine kuu</a>
                    <?php else: ?>
                        <span class="month-btn disabled">← Eelmine kuu</span>
                    <?php endif; ?>
                    <?php if ($nextMonthUrl !== ''): ?>
                        <a class="month-btn" href="<?= htmlspecialchars($nextMonthUrl) ?>">Järgmine kuu →</a>
                    <?php else: ?>
                        <span class="month-btn disabled">Järgmine kuu →</span>
                    <?php endif; ?>
                </div>
            <?php endif; ?>
        </div>
    <?php endif; ?>
</div>
<script>
(() => {
	const monthForm = document.getElementById("month-form");
	const monthSelect = document.getElementById("month-select");
	if (monthForm && monthSelect) {
		monthSelect.addEventListener("change", () => monthForm.submit());
	}
})();
</script>
</body>
</html>
