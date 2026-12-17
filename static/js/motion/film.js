import * as THREE from 'three';
import {RoomEnvironment} from 'three/addons/environments/RoomEnvironment.js';
import {OBJLoader} from 'three/addons/loaders/OBJLoader.js';
import {makePlayer, makeBricks, makeDebris, makeVertex, makeIsland} from 'models';

export const duration = 22;
const {sin,cos,PI} = Math;
const turn = PI*2;
const mix = (a,b,t) => a+(b-a)*t;
const unit = x => Math.max(0,Math.min(1,x));
const ramp = (t,a,b) => unit((t-a)/(b-a));
const ease = (t,a,b) => {
    const p = ramp(t,a,b);
    return p*p*(3-2*p);
};
const out = (t,a,b) => 1-(1-ramp(t,a,b))**4;
const snap = (t,a,b) => {
    const p = ramp(t,a,b)-1;
    return 1+2.6*p*p*p+1.6*p*p;
};
const noise = i => (1+sin(i*537.32+0.38)*cos(i*43.73+8))*0.5;
const white = '#fffaff', acid = '#dbff41', dark = '#25104a';

function setupStage(canvas) {
    const renderer = new THREE.WebGLRenderer({canvas,alpha:true,antialias:true});
    renderer.shadowMap.enabled = true;
    renderer.shadowMap.type = THREE.PCFShadowMap;
    const scene = new THREE.Scene();
    // At z=0 a scene unit spans 100 design pixels.
    const camera = new THREE.PerspectiveCamera(2*Math.atan(9.6/18)*180/PI,9/16,0.1,100);
    camera.position.z = 18;
    const studio = new RoomEnvironment();
    const pmrem = new THREE.PMREMGenerator(renderer);
    scene.environment = pmrem.fromScene(studio,0.025).texture;
    scene.environmentIntensity = 0.46;
    studio.dispose();
    pmrem.dispose();

    const key = new THREE.DirectionalLight(0xfff1de,2.25);
    key.position.set(-7,9,6);
    key.castShadow = true;
    key.shadow.mapSize.set(1024,1024);
    key.shadow.normalBias = 0.026;
    Object.assign(key.shadow.camera,{left:-8,right:8,bottom:-8,top:8,near:0.1,far:32});
    key.shadow.camera.updateProjectionMatrix();
    const edge = new THREE.DirectionalLight(0xbdeaff,3.8);
    edge.position.set(4,4,-5);
    scene.add(key,edge,new THREE.HemisphereLight(0xffdeff,0xa868ff,0.68));
    return {scene, camera, renderer};
}

function surface(w,h) {
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    return canvas.getContext('2d');
}

// Paint the three sky exposures and fixed dither once, before the clock runs.
function exposure(colors) {
    const ctx = surface(540,960);
    const gradient = ctx.createRadialGradient(246,444,4,270,480,572);
    colors.forEach((color,i) => gradient.addColorStop(i/(colors.length-1),color));
    ctx.fillStyle = gradient;
    ctx.fillRect(0,0,540,960);
    const data = ctx.getImageData(0,0,540,960);
    let seed = 28;
    for (let i=0; i<data.data.length; i+=4) {
        seed = (1664525*seed+1013904223) >>> 0;
        const grain = 11*(seed/4294967296-0.5);
        for (let j=i; j<i+3; j++) data.data[j] += grain;
    }
    ctx.putImageData(data,0,0);
    return ctx.canvas;
}

function sparkle(ctx,x,y,r,color) {
    ctx.fillStyle = color;
    ctx.beginPath();
    ctx.moveTo(x,y-r*1.35);
    ctx.quadraticCurveTo(x+r*0.08,y-r*0.07,x+r,y);
    ctx.quadraticCurveTo(x+r*0.08,y+r*0.07,x,y+r*1.35);
    ctx.quadraticCurveTo(x-r*0.08,y+r*0.07,x-r,y);
    ctx.quadraticCurveTo(x-r*0.08,y-r*0.07,x,y-r*1.35);
    ctx.fill();
}

function skyArt(ctx,skies,t,flight) {
    const light = ease(t,5.48,5.96)-ease(t,7.83,8.17)+ease(t,9.64,10)-ease(t,11.44,11.96);
    const blue = ease(t,12.42,13.4)-ease(t,17.42,18.3);
    ctx.drawImage(skies[0],0,0,1080,1920);
    if (light+blue > 0) {
        ctx.globalAlpha = light+blue;
        ctx.drawImage(skies[blue ? 2 : 1],0,0,1080,1920);
        ctx.globalAlpha = 1;
    }
    ctx.save();
    ctx.translate(540,960);
    ctx.rotate(0.19*sin(flight*2));
    const burst = 0.62*ease(t,7.6,8.13)*(1-ease(t,8.24,9.76)) +
        ease(t,12,12.84)*(1-ease(t,13,14.2)) + ease(t,15.2,16.3)*(1-ease(t,16.6,17.92));
    for (let i=0; i<168; i++) {
        const a = i*2.39996;
        const r = 95+((i*351+t/duration*2160*(1+i%3)+burst*540)%1080);
        const x = cos(a)*r, y = sin(a)*r;
        ctx.globalAlpha = (0.28+0.58*noise(i))*ease(r,95,160)*(1-ease(r,1060,1175));
        if (i%9 === 0) sparkle(ctx,x,y,10+8*sin(flight*14+i),i%2 ? white : acid);
        else {
            ctx.fillStyle = white;
            ctx.beginPath();
            ctx.ellipse(x,y,1+i%3+burst*noise(i)*103,1+i%3,a,0,turn);
            ctx.fill();
        }
    }
    ctx.rotate(-0.49+0.3*sin(flight));
    for (let i=0; i<4; i++) {
        const radius = 655+86*i+sin(flight*3+i)*52;
        ctx.strokeStyle = light > 0.5 ? '#8841eb' : white;
        ctx.globalAlpha = i === 1 ? 0.72 : 0.34;
        ctx.lineWidth = i === 1 ? 3.5 : 1.8;
        ctx.beginPath();
        ctx.ellipse(0,0,radius,radius*0.74,0,0,turn);
        ctx.stroke();
        const a = flight*(i+1)+i*4.2;
        sparkle(ctx,cos(a)*radius,sin(a)*radius*0.74,18+i*5,i%2 ? white : acid);
    }
    ctx.restore();
    typeArt(ctx,t,'PLAY',13.05,16.27,white);
}

function stamp(image) {
    const ctx = surface(1120,334);
    // Stacked silhouettes give the original sticker lettering a deep, inked edge.
    ctx.drawImage(image,16,14);
    ctx.globalCompositeOperation = 'source-in';
    ctx.fillStyle = '#380c88';
    ctx.fillRect(0,0,1120,334);
    ctx.globalCompositeOperation = 'source-over';
    for (let i=0; i<9; i++) ctx.drawImage(ctx.canvas,0,4);
    ctx.drawImage(image,16,14);
    return ctx.canvas;
}

function wordmark(ctx,logo,t,y,angle,scale) {
    if (scale<=0) return;
    ctx.save();
    ctx.translate(503,y);
    ctx.rotate(angle);
    ctx.scale(scale,scale);
    const cuts = [0,196,318,455,578,697,871,936,1120];
    if (t>=0.93) {
        ctx.drawImage(logo,-560,-150);
    } else {
        for (let i=0; i<8; i++) {
            const p = 1-snap(t,0.049*i,0.049*i+0.58);
            const width = cuts[i+1]-cuts[i];
            const dy = (i%2 ? 1 : -1)*p*2350;
            ctx.drawImage(logo,cuts[i],0,width,334,cuts[i]-560,dy-150,width+0.6,334);
        }
    }
    sparkle(ctx,375,-98,32+18*cos(9*t),white);
    sparkle(ctx,-426,118,22+16*sin(8*t),white);
    ctx.restore();
}

function typeArt(ctx,t,word,start,finish,color) {
    if (t<start || t>=finish) return;
    ctx.save();
    const enter = t-start;
    const leave = ease(t,finish-0.34,finish);
    const impact = word === 'BREAK';
    const play = word === 'PLAY';
    const center = impact ? 963 : play ? 413 : 475;
    ctx.translate(502,center-(center+400)*leave);
    ctx.rotate(-0.085-0.14*leave+(impact ? 0.095*sin(4*enter) : 0));
    ctx.transform(1,0,-0.09,1,0,0);
    ctx.font = '700 250px Ubuntu, sans-serif';
    ctx.lineJoin = 'round';
    ctx.lineWidth = 7;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    const widths = [...word].map(c => ctx.measureText(c).width-4);
    const length = widths.reduce((a,b) => a+b);
    ctx.scale(828/length,play ? 1.53 : 1.32);
    let x = -length/2;
    widths.forEach((width,i) => {
        const fly = 1-snap(enter,i*0.044,0.51+i*0.044);
        const dy = fly*(impact && i%2 ? 1050 : -1050);
        x += width/2;
        if (impact) {
            // The shockwave breaks the type into a pair of receding outlines.
            const shock = out(enter,0.35,1.54);
            ctx.lineWidth = 3;
            ctx.globalAlpha = 0.86*shock;
            ctx.strokeStyle = acid;
            ctx.strokeText(word[i],x,dy+224*shock);
            ctx.strokeText(word[i],x,dy-224*shock);
            ctx.globalAlpha = 1;
        }
        if (impact || play) {
            ctx.lineWidth = 21;
            ctx.strokeStyle = play ? '#5337c5' : dark;
            ctx.strokeText(word[i],x,dy+9);
            ctx.strokeText(word[i],x,dy);
        }
        ctx.lineWidth = 7;
        ctx.strokeStyle = color;
        ctx.fillStyle = color;
        ctx.strokeText(word[i],x,dy);
        ctx.fillText(word[i],x,dy);
        x += width/2;
    });
    ctx.restore();
}

function titles(ctx,logo,t,flight) {
    ctx.clearRect(0,0,1080,1920);
    if (t>=1.8 && t<5.68) {
        const dive = ease(t,4.88,5.68);
        wordmark(ctx,logo,t-1.8,545-56*out(t,2.6,5)-1150*dive,-0.116+0.06*sin(t*3),0.79+dive);
    }
    typeArt(ctx,t,'CREATE',5.73,7.97,dark);
    typeArt(ctx,t,'BREAK',7.9,9.92,acid);
    typeArt(ctx,t,'REBUILD',9.84,11.96,dark);

    if (t>17.65) {
        const exit = ease(t,21.04,21.9);
        const enter = out(t,17.8,18.94);
        wordmark(ctx,logo,t-17.65,1000+580*(1-enter)+1350*exit,-0.083+0.04*sin(3*t),0.79+0.1*exit);
        ctx.save();
        ctx.translate(503,1275+1150*(1-snap(t,18.57,19.28)+exit));
        ctx.font = '700 62px Ubuntu, sans-serif';
        ctx.textAlign = 'center';
        ctx.fillStyle = white;
        ctx.fillText('vertexia.xyz',0,0);
        ctx.restore();
    }
    // A few specular glints on the near plane.
    for (const [x,y,i] of [[152,681,0],[920,1220,1],[831,380,2],[228,1507,3]]) {
        const s = 0.5+0.5*cos(16*flight+i*2);
        sparkle(ctx,x+37*sin(flight*4+i),y+60*cos(flight*3+i),s*45,white);
    }
    // Let the glint on the chest print wipe the lens as the shot changes.
    if (t>5.55 && t<6.04) {
        const iris = ease(t,5.55,5.78)-ease(t,5.78,6.04);
        sparkle(ctx,540,960,2510*iris,white);
    }
}

function pose(player,t) {
    const {root,head,arms,legs} = player;
    root.visible = t<5.78 || t>=12.62;
    if (!root.visible) return;
    // Negative time joins the last push-in to the first close-up without a cut.
    const u = t>=12.62 ? t-duration : t;
    const leap = out(u,0.36,1.98);
    const close = ease(u,-0.94,0.26);
    const dive = ramp(u,4.82,5.81)**3;
    const float = sin(u*3.47);
    const fly = ease(u,1.25,2.52);
    let energy = 0.7+0.3*sin(3.4*u), wave = 0;
    let size = mix(1.30,4.45,close)-3.03*leap+0.06*float+dive*18;
    let x = 0.32*float*(1-dive);
    let y = mix(3.46,-5.88,close)+5.68*leap-1.52*fly+0.17*float;
    let z = 0;
    let yaw = -0.38+0.32*sin(u*2.56)+turn*ease(u,0.62,1.87);
    let roll = -0.24+0.39*sin(u*2.46)*(1-dive)+turn*dive;
    let nod = -0.11+0.1*float;
    if (t>=12.62 && t<18.4) {
        const jump = ease(t,15.14,16.56);
        const settle = ease(t,17,18.4);
        const appear = out(t,12.62,13.93);
        size = mix(0.74*appear+0.62*jump,size,settle);
        x = mix(-0.29+0.14*sin(2*t),x,settle);
        y = mix(0.10+0.06*sin(3.47*t)+1.85*jump,y,settle);
        z = mix(1.68*jump,z,settle);
        yaw = mix(-0.44+0.25*sin(3.47*t)+turn*(jump-1),yaw,settle);
        roll = mix(0.05+0.39*jump,roll,settle);
        nod = mix(0.15-0.28*jump,nod,settle);
        wave = 1-jump;
        energy = mix(jump,energy,settle);
    }
    root.scale.setScalar(size);
    root.position.set(x,y,z);
    root.rotation.set(nod,yaw,roll);
    head.rotation.set(0.05+0.1*float,0.25-0.14*sin(2.56*u),0.115*cos(u*3));
    arms[0].rotation.set(-1.27*energy,0.06,-0.24-0.85*energy);
    arms[1].rotation.set(-0.34-0.38*energy,0.18,0.42+1.42*energy+wave*(2.14+0.31*float));
    legs[0].rotation.set(-0.16-0.99*energy,0.25,-0.18-0.16*energy);
    legs[1].rotation.set(0.14+0.65*energy,0,0.16+0.33*energy);
}

function build(blocks,t) {
    const scatter = out(t,7.82,9.5);
    const release = ease(t,11.39,11.96);
    blocks.forEach(({item,x,y,target,from,to},i) => {
        item.visible = t>=5.4 && t<11.96;
        if (!item.visible) return;
        const a = i*2.4, r = noise(i);
        const join = snap(t,5.4+i*0.012,6.33+i*0.012);
        const rebuild = snap(t,9.18+i*0.012,10.25+i*0.012);
        const spin = (1-join)*2+(scatter-rebuild)*2.8+release;
        const expansion = (1-join)*16+(scatter-rebuild)*(3+6*r)+14*release;
        const px = mix(x*0.89,target.x*0.79,rebuild);
        const py = mix(y*0.89,target.y*0.79,rebuild);
        const pulse = sin(PI*ramp(t,7.5,7.92))*0.09;
        const drift = ease(t,7.85,8.48)*(1-ease(t,9.27,10.26));
        const yaw = sin(t*3)*0.41;
        item.position.set(px*cos(yaw)+cos(a+drift*0.52)*expansion,
            py-0.81+sin(a+drift*0.52)*expansion-0.25*sin(4*t),-px*sin(yaw)+spin*(r*7-2)+pulse*22);
        item.rotation.set(spin+i*spin*0.09,yaw+spin,spin*2+drift*(t-8)*3);
        item.scale.setScalar((0.87+0.22*scatter-0.32*rebuild)*(1-release));
        item.material.color.copy(from).lerp(to,ease(t,8.67+r*0.68,9.37+r*0.68));
    });
}

function orbit(debris,t,flight) {
    const zoom = ease(t,5.06,5.84)-ease(t,11.28,12.46) +
        0.62*(ease(t,12.71,13.4)-ease(t,15.46,16.6));
    debris.forEach((item,i) => {
        const a = i*2.39996+flight*(i%2 ? 1 : -1);
        const r = 5.3+3.9*noise(i)+zoom*3;
        item.position.set(r*cos(a),1.35*r*sin(a),-4+7*sin(i*38+flight*3));
        item.rotation.set(a*2,i+flight*2,flight+i);
        item.scale.setScalar(0.42+1.13*noise(i+90));
    });
}

function reveal(vertex,island,t) {
    vertex.visible = t>=11.28 && t<13.64;
    const emerge = out(t,11.28,12.24);
    const through = ramp(t,12.32,13.64)**3;
    const align = 1-ease(t,12.41,13.2);
    vertex.scale.setScalar(0.94*emerge+11*through);
    vertex.rotation.set((-0.29+0.32*sin(4*t))*align,(-0.39+turn*(1-emerge))*align,0.14+through*1.35);
    vertex.position.set(0,-7*through,4*through);
    const {root,drops,flag,shadow} = island;
    root.visible = t>12.62 && t<18.28;
    if (!root.visible) return;
    const rise = out(t,12.62,14.18);
    const jump = ease(t,15.14,16.56);
    const fall = ease(t,16.9,18.28);
    root.position.set(0,-2.14-1.6*jump-15*fall,0);
    root.rotation.set(0.32+0.1*sin(3*t),-0.52+0.98*ease(t,13,15.75)+turn*ease(t,16.54,18.25),0.08*sin(t*3));
    root.scale.setScalar((0.93-0.24*jump)*rise);
    shadow.material.opacity = 0.6*(1-jump);
    flag.rotation.y = -0.41+0.27*sin(t*5);
    drops.forEach((drop,i) => {
        const p = (t*0.83+noise(i))%1;
        drop.position.set(sin(i)*0.57,-7*p,4.68+p*0.62);
        drop.scale.setScalar(1-p*p);
    });
}

export async function createFilm(background, canvas, foreground) {
    const {scene,camera,renderer} = setupStage(canvas);
    const images = new THREE.ImageLoader();
    const [head,face,icon,logo] = await Promise.all([
        new OBJLoader().loadAsync('/assets/char/Head.obj'),
        images.loadAsync('/assets/faces/0.png'),
        images.loadAsync('/static/useful/icons/verticec.png'),
        images.loadAsync('/static/branding/VERTEXIA.png'),
        document.fonts.load('700 250px Ubuntu')
    ]);
    const print = surface(icon.width,icon.height);
    print.drawImage(icon,0,0);
    print.globalCompositeOperation = 'source-in';
    print.fillStyle = white;
    print.fillRect(0,0,icon.width,icon.height);
    const symbol = new THREE.CanvasTexture(print.canvas);
    symbol.colorSpace = THREE.SRGBColorSpace;
    const player = makePlayer(scene,head,face,symbol);
    const blocks = makeBricks(scene);
    const debris = makeDebris(scene);
    const vertex = makeVertex(scene);
    const island = makeIsland(scene,symbol);
    const sticker = stamp(logo);
    const ctx = background.getContext('2d',{alpha:false});
    const type = foreground.getContext('2d');
    const accent = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();
    const skies = [
        exposure(['#ffc9fc','#c07aff',accent,'#4e16b6','#1b074d']),
        exposure(['#ffffff','#fff5dc','#ffe1fe','#dabaff','#bb88fa']),
        exposure(['#fff9de','#aaffe9','#43caff','#547afa','#4223bb'])
    ];
    await renderer.compileAsync(scene,camera);

    // Every transform is a function of absolute seconds. No accumulated physics,
    // intervals or random values, including the last-to-first frame transition.
    return seconds => {
        const t = seconds % duration;
        const flight = turn*t/duration;
        skyArt(ctx,skies,t,flight);
        pose(player,t);
        build(blocks,t);
        orbit(debris,t,flight);
        reveal(vertex,island,t);
        renderer.render(scene,camera);
        titles(type,sticker,t,flight);
    };
}
