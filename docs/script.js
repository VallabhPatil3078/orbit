// Copy buttons
const announce = document.getElementById('announce');

document.querySelectorAll('.copy').forEach((button) => {
    let timer;
    button.addEventListener('click', async () => {
        const source = document.getElementById(button.dataset.copy);
        let message = 'Copied';
        try {
            await navigator.clipboard.writeText(source.textContent);
        } catch {
            // No clipboard access: select the text so that Ctrl+C works.
            getSelection().selectAllChildren(source);
            message = 'Selected';
        }
        button.textContent = message;
        announce.textContent = message === 'Copied' ? 'Copied' : 'Could not copy. The command is selected.';
        clearTimeout(timer);
        timer = setTimeout(() => {
            button.textContent = 'Copy';
            announce.textContent = '';
        }, 2000);
    });
});

// Name the current release. The link works without this.
fetch('https://api.github.com/repos/VallabhPatil3078/orbit/releases/latest')
    .then((res) => (res.ok ? res.json() : Promise.reject(res.status)))
    .then(({ tag_name: tag }) => {
        if (tag) document.getElementById('release').textContent = `the latest release (${tag})`;
    })
    .catch(() => {});

// Ring diagram. The HTML holds the finished state; this plays the run that
// leads to it. Angles are in degrees on each ring's ellipse.
const rings = { 1: [205, 66], 2: [290, 112], 3: [370, 160] };
const TILT = (-14 * Math.PI) / 180;

const tasks = {
    docs: { ring: 1, angle: 48, steps: [[0, 'waiting'], [1000, 'skipped']] },
    format: { ring: 1, angle: -35, travel: 50, run: [1300, 2400], steps: [[0, 'waiting'], [1300, 'running'], [2400, 'passed']] },
    lint: { ring: 1, angle: 150, travel: 50, run: [1300, 2600], steps: [[0, 'waiting'], [1300, 'running'], [2600, 'passed']] },
    test: { ring: 2, angle: 110, travel: 25, run: [2900, 4200], steps: [[0, 'waiting'], [2900, 'running'], [4200, 'failed']] },
    build: { ring: 3, angle: -60, steps: [[0, 'waiting'], [4700, 'not run']] },
};
const END = 5000;

const lines = [...document.querySelectorAll('.l')];
const replay = document.getElementById('replay');
let frame;

function place(task, degrees) {
    const [rx, ry] = rings[task.ring];
    const a = (degrees * Math.PI) / 180;
    const x = rx * Math.cos(a);
    const y = ry * Math.sin(a);
    const px = x * Math.cos(TILT) - y * Math.sin(TILT);
    const py = x * Math.sin(TILT) + y * Math.cos(TILT);
    task.el.setAttribute('transform', `translate(${px.toFixed(1)} ${py.toFixed(1)})`);
}

function draw(time) {
    for (const line of lines) line.classList.toggle('pending', time < Number(line.dataset.at));
    for (const task of Object.values(tasks)) {
        const state = task.steps.filter(([at]) => at <= time).pop()[1];
        if (task.el.dataset.state !== state) {
            task.el.dataset.state = state;
            task.el.querySelector('.status').textContent = state;
        }
        if (task.run) {
            const [from, to] = task.run;
            const p = Math.min(1, Math.max(0, (time - from) / (to - from)));
            place(task, task.angle + task.travel * (1 - p) ** 2);
        }
    }
}

function play() {
    cancelAnimationFrame(frame);
    const start = performance.now();
    const tick = (now) => {
        const time = Math.max(0, now - start);
        draw(time);
        if (time < END) frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
}

for (const [name, task] of Object.entries(tasks)) {
    task.el = document.querySelector(`[data-task="${name}"]`);
}

replay.hidden = false;
replay.addEventListener('click', play);
if (!matchMedia('(prefers-reduced-motion: reduce)').matches) play();
