const get = id => document.getElementById(id);
const query = new URLSearchParams(location.search);
const clean = () => document.body.classList.toggle('clean');
const clock = seconds => '00:' + String(Math.floor(seconds)).padStart(2, '0');

if (query.has('clean')) clean();

async function start() {
    const {createFilm, duration} = await import('film');
    const render = await createFilm(get('sky'), get('world'), get('type'));
    const range = document.querySelector('input');
    const play = get('play');
    let position = Math.max(0, Math.min(duration, Number(query.get('t')) || 0));
    let playing = false;
    let origin, request;

    range.max = duration;
    get('duration').textContent = clock(duration);

    function draw(time) {
        position = time;
        render(time);
        range.value = time;
        range.style.setProperty('--progress', time / duration * 100 + '%');
        if (get('time').textContent !== clock(time)) get('time').textContent = clock(time);
    }

    function tick(now) {
        draw((Math.max(0, now - origin) / 1000) % duration);
        request = requestAnimationFrame(tick);
    }

    function setPlaying(value) {
        cancelAnimationFrame(request);
        playing = value;
        const label = playing ? 'Pause' : 'Play';
        play.setAttribute('aria-label', label);
        play.title = label + ' (Space)';
        play.classList.toggle('playing', playing);
        if (playing && !document.hidden) {
            origin = performance.now() - position * 1000;
            request = requestAnimationFrame(tick);
        }
    }

    function restart() {
        draw(0);
        setPlaying(true);
    }

    const fullscreen = get('fullscreen');
    fullscreen.hidden = !document.fullscreenEnabled;
    fullscreen.onclick = async () => {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await document.documentElement.requestFullscreen();
    };
    document.addEventListener('fullscreenchange', () => {
        const label = document.fullscreenElement ? 'Exit fullscreen' : 'Fullscreen';
        fullscreen.title = label + ' (F)';
        fullscreen.setAttribute('aria-label', label);
    });

    play.onclick = () => setPlaying(!playing);
    get('restart').onclick = restart;
    get('clean').onclick = clean;
    get('frame').onclick = () => {
        if (document.body.classList.contains('clean')) clean();
    };
    range.oninput = () => {
        setPlaying(false);
        draw(range.valueAsNumber);
    };
    document.addEventListener('keydown', event => {
        if (event.altKey || event.ctrlKey || event.metaKey || event.repeat) return;
        switch (event.key.toLowerCase()) {
            case ' ': setPlaying(!playing); break;
            case 'r': restart(); break;
            case 'f': if (!fullscreen.hidden) fullscreen.click(); break;
            case 'h': clean(); break;
            case 'escape': document.body.classList.remove('clean'); break;
            case 'arrowright':
            case 'arrowleft':
                setPlaying(false);
                draw(Math.min(duration, Math.max(0, position + (event.key === 'ArrowRight' ? 1 : -1) / 60)));
                break;
            default: return;
        }
        event.preventDefault();
    });
    document.addEventListener('visibilitychange', () => setPlaying(playing));
    draw(position);
    get('controls').inert = false;
    get('status').remove();
    setPlaying(!query.has('paused'));
}

start().catch(error => {
    console.error(error);
    get('status').textContent = 'Could not load the film. Check your connection and WebGL 2 support, then reload.';
});
