import * as THREE from 'three';
import {RoundedBoxGeometry} from 'three/addons/geometries/RoundedBoxGeometry.js';
import {mergeGeometries} from 'three/addons/utils/BufferGeometryUtils.js';

const violet = 0x8034f7, grape = 0x4814be, ink = 0x211337, lemon = 0xffc113;
const milk = 0xfffaff, lime = 0xcbff20, aqua = 0x47eeff, pink = 0xff408e;
const chrome = new THREE.MeshStandardMaterial({color: 0xe9ddff, roughness: 0.18, metalness: 0.86});
const plastic = new Map();
const shapes = new Map();

function material(color) {
    if (color.isMaterial) return color;
    if (!plastic.has(color)) {
        plastic.set(color, new THREE.MeshStandardMaterial({color, roughness: 0.29, metalness: 0.07}));
    }
    return plastic.get(color);
}

function group(parent, x = 0, y = 0, z = 0) {
    const node = new THREE.Group();
    parent.add(node);
    node.position.set(x, y, z);
    return node;
}

function mesh(parent, geometry, color, x = 0, y = 0, z = 0) {
    const item = new THREE.Mesh(geometry, material(color));
    item.castShadow = item.receiveShadow = true;
    item.position.set(x, y, z);
    parent.add(item);
    return item;
}

function box(parent, color, w, h, d, x, y, z, radius = 0.055) {
    const key = [w,h,d,radius].join('/');
    if (!shapes.has(key)) shapes.set(key, new RoundedBoxGeometry(w,h,d,1,radius));
    return mesh(parent, shapes.get(key), color, x,y,z);
}

const cylinder = new THREE.CylinderGeometry(1,1,1,48);
function disk(parent, color, r, h, x, y, z) {
    const item = mesh(parent, cylinder, color, x,y,z);
    item.scale.set(r,h,r);
    return item;
}

// Consolidate fixed parts in local space. Moving joints stay independent.
function batch(node) {
    const sets = new Map();
    for (const child of node.children) {
        child.updateMatrix();
        const geo = child.geometry.index ? child.geometry.toNonIndexed() : child.geometry.clone();
        geo.applyMatrix4(child.matrix);
        if (!sets.has(child.material)) sets.set(child.material, []);
        sets.get(child.material).push(geo);
    }
    node.clear();
    sets.forEach((list, mat) => mesh(node, mergeGeometries(list), mat));
    return node;
}

function badge(parent, map, size, x, y, z) {
    const print = new THREE.MeshBasicMaterial({map, transparent: true, depthWrite: false});
    const item = mesh(parent, new THREE.PlaneGeometry(size,size), print, x,y,z);
    item.castShadow = false;
    return item;
}

export function makePlayer(scene, headModel, face, symbol) {
    const root = group(scene);
    const head = group(root, 0,1.69,0);
    const skull = headModel.children[0].geometry;
    skull.center();
    const skin = document.createElement('canvas');
    skin.width = skin.height = 512;
    const paint = skin.getContext('2d');
    paint.fillStyle = '#ffb616';
    paint.fillRect(0,0,512,512);
    paint.drawImage(face, 0,0,512,512);
    const map = new THREE.CanvasTexture(skin);
    map.colorSpace = THREE.SRGBColorSpace;
    mesh(head, skull, new THREE.MeshStandardMaterial({map, roughness: 0.46}));
    head.scale.setScalar(1.25);

    // Padded headband, chrome yokes and concentric ear cups.
    const band = group(head);
    const arc = new THREE.TorusGeometry(0.75,0.091,16,56,Math.PI);
    mesh(band, arc, ink, 0,0.035,0).scale.z = 1.8;
    mesh(band, arc, violet, 0,0.094,-0.01).scale.z = 1.95;
    for (const s of [-1,1]) {
        box(band,chrome,0.11,0.42,0.23,s*0.733,0.27,0);
        for (const [color,x,r,h] of [[ink,0.62,0.356,0.18],[violet,0.76,0.39,0.17],
            [chrome,0.85,0.33,0.045],[grape,0.885,0.28,0.06],[lime,0.923,0.14,0.03]]) {
            disk(band,color,r,h,s*x,0,0).rotation.z = Math.PI/2;
        }
    }
    batch(band);
    box(root, violet,2,1.96,1.08,0,0,0,0.12);
    box(root, grape,1.97,0.21,1.1,0,-0.9,0);
    box(root, grape,1.91,0.8,0.84,0,0.73,-0.4,0.3);
    box(root, violet,2.1,0.46,1.36,0,0.94,-0.12,0.21);
    badge(root,symbol,0.95,0,-0.05,0.545);
    const arms = [], legs = [];
    for (const s of [-1,1]) {
        const arm = group(root,s*1.48,0.54,0);
        box(arm,violet,0.97,1.33,1.04,0,-0.20,0,0.12);
        box(arm,grape,0.96,0.2,1.03,0,-0.89,0);
        box(arm,milk,0.986,0.14,1.055,0,-0.55,0);
        box(arm,lemon,0.87,0.65,0.93,0,-1.23,0,0.115);
        arms.push(batch(arm));
        const leg = group(root,s*0.49,-0.86,0);
        box(leg,ink,0.96,1.68,0.97,0,-0.81,0,0.1);
        box(leg,milk,1,0.48,1.24,0,-1.67,0.11,0.12);
        box(leg,grape,1.02,0.16,1.25,0,-1.86,0.11);
        box(leg,lime,0.62,0.12,0.08,0,-1.6,0.71);
        legs.push(batch(leg));
    }
    return {root,head,arms,legs};
}

// Each piece has a real bevel and a raised stud facing the camera.
const tile = new THREE.Group();
box(tile,milk,0.99,0.99,0.78,0,0,0,0.075);
disk(tile,milk,0.30,0.18,0,0,0.465).rotation.x = Math.PI/2;
const brick = batch(tile).children[0].geometry;

export function makeBricks(scene) {
    // Both sprites have 46 studs. Each individual brick survives the explosion.
    const studs = rows => rows.flatMap((row,y) => [...row].flatMap((c,x) =>
        c === '.' ? [] : [{x:x-(row.length-1)/2,y:(rows.length-1)/2-y}]));
    const heart = studs([
        '.XX...XX.',
        'XXXX.XXXX',
        'XXXXXXXXX',
        'XXXXXXXXX',
        '.XXXXXXX.',
        '..XXXXX..',
        '...XXX...',
        '....X....'
    ]);
    const vertex = studs([
        '.......XX.',
        '....XXXXXX',
        '.XXXXXXXXX',
        'XXX....XX.',
        'XXX....XX.',
        '.XXX...XX.',
        '..XXX.XX..',
        '...XXXXX..',
        '.....XXX..',
        '.....X....'
    ]);
    return heart.map(({x,y},i) => {
        const highlight = x === -3 && y === 1.5 || x === -2 && y === 2.5;
        const color = highlight ? milk : y < -1 ? 0xcd155f : y < 1 ? 0xff206a : pink;
        const item = mesh(scene,brick,material(color).clone());
        return {item,x,y,target:vertex[i],from:new THREE.Color(color),to:new THREE.Color(i%5 ? violet : grape)};
    });
}

export function makeDebris(scene) {
    return Array.from({length: 28}, (_,i) =>
        mesh(scene,brick,[violet,lemon,pink,aqua,chrome,lime,milk][i%7]));
}

// Sweep the three bowed edges of the Vertex icon around its three nodes.
export function makeVertex(scene) {
    const root = group(scene);
    const nodes = [[-2.95,1.42],[3.02,3.05],[1.45,-2.86]].map(([x,y]) => new THREE.Vector3(x,y,0));
    const core = new THREE.MeshStandardMaterial({color:0xb25aff,metalness:0.62,roughness:0.19});
    const sphere = new THREE.SphereGeometry(1.45,48,32);
    nodes.forEach((a,i) => {
        const b = nodes[(i+1)%3];
        const control = a.clone().add(b).multiplyScalar(0.72);
        mesh(root,new THREE.TubeGeometry(new THREE.QuadraticBezierCurve3(a,control,b),36,0.74,32),core);
        mesh(root,sphere,core,a.x,a.y,0);
    });
    batch(root);
    for (let i=0; i<3; i++) {
        const ring = mesh(root,new THREE.TorusGeometry(5.2+i*0.57,i === 1 ? 0.08 : 0.027,8,140),i === 1 ? lime : chrome);
        ring.rotation.set(0.26*i,0.34*(i-1),0);
    }
    return root;
}

function tree(parent,x,y,z,height,color) {
    box(parent,0x743260,0.28,height*0.65,0.28,x,y+height*0.32,z);
    for (let i=0; i<3; i++) {
        const width = (0.72-0.17*i)*height;
        box(parent,color,width,height*0.32,width,x,y+height*(0.6+i*0.24),z,0.09);
    }
}

export function makeIsland(scene, symbol) {
    const root = group(scene);
    const land = group(root);
    for (let x=-4; x<=4; x++) {
        for (let z=-4; z<=4; z++) {
            const distance = Math.hypot(x,z);
            if (distance > 4.45) continue;
            const depth = 1.2 + (4.5-distance)*0.82 + Math.sin(x*92+z*38)*0.64;
            const river = x === 0 && z > 0;
            const grass = river ? aqua : (x+z)%2 ? 0x99ec32 : 0x6adb42;
            box(land, (x-z)%2 ? 0x6225bc : grape,1,depth,1,x,-depth/2-0.22,z);
            box(land,grass,1,0.36,1,x,-0.1,z);
            disk(land,grass,0.28,0.16,x,0.14,z);
        }
    }
    tree(land,-2.7,0,-0.85,2.55,0x17ce8d);
    tree(land,-3.3,0,1,1.46,lime);
    tree(land,2.94,0,0,2.05,pink);
    tree(land,2.2,0,1.5,1.2,0xff9632);
    for (let i=0; i<4; i++) {
        const fall = box(land,i%2 ? 0x25caff : aqua,0.29,6-i*0.5,0.45,i*0.26-0.39,-2.94+i*0.25,4.41);
        fall.rotation.x = -0.07;
    }
    [pink,lemon,lime,aqua,violet].forEach((color,i) => {
        const arch = new THREE.TorusGeometry(5.45-i*0.42,0.23,12,72,Math.PI);
        mesh(land,arch,color,0,0.1,-3.12);
    });
    for (const s of [-1,1]) {
        for (let i=0; i<4; i++) {
            box(land,milk,1.3,0.86+Math.sin(i)*0.8,1.25,s*(3.25+i),0.38,-3,0.27);
        }
    }
    batch(land);
    const shade = document.createElement('canvas');
    shade.width = shade.height = 128;
    const ctx = shade.getContext('2d');
    const shadowInk = ctx.createRadialGradient(64,64,0,64,64,64);
    shadowInk.addColorStop(0,'#2a0864');
    shadowInk.addColorStop(1,'#2a086400');
    ctx.fillStyle = shadowInk;
    ctx.fillRect(0,0,128,128);
    const shadow = mesh(root,new THREE.PlaneGeometry(3.8,2.4),new THREE.MeshBasicMaterial({
        map:new THREE.CanvasTexture(shade),transparent:true,depthWrite:false
    }),-0.3,0.23,0);
    shadow.rotation.x = -Math.PI/2;
    shadow.castShadow = false;
    const drops = Array.from({length: 12}, (_,i) => box(root,i%2 ? milk : aqua,0.15,0.36,0.17,0,0,0));
    const flag = group(root,1.67,0,-1.2);
    disk(flag,chrome,0.052,3.5,0,1.75,0);
    box(flag,violet,1.26,0.93,0.10,0.62,3,0);
    badge(flag,symbol,0.66,0.61,3,0.055);
    return {root,drops,flag,shadow};
}
