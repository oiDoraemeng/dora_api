<template>
  <div
    class="gugu-scene"
    :class="{ 'is-dragging': dragging }"
    role="img"
    tabindex="0"
    :aria-label="`${t('home.gugu.character')}. ${t('home.gugu.dragHint')}`"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="onPointerUp"
    @pointercancel="onPointerUp"
    @pointerleave="onPointerLeave"
    @keydown="onKeyDown"
  >
    <canvas ref="canvas" aria-hidden="true"></canvas>
    <img v-if="!sceneReady" :src="mascotImage" :alt="t('home.gugu.character')" />
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import * as THREE from 'three'
import mascotImage from '@/assets/gugu-mascot.png'

const { t } = useI18n()
const canvas = ref<HTMLCanvasElement | null>(null)
const sceneReady = ref(false)
const dragging = ref(false)

let renderer: THREE.WebGLRenderer | null = null
let scene: THREE.Scene | null = null
let camera: THREE.PerspectiveCamera | null = null
let character: THREE.Group | null = null
let animationFrame = 0
let resizeObserver: ResizeObserver | null = null
let pointerId: number | null = null
let previousPointerX = 0
let previousPointerY = 0
let rotationY = -0.12
let rotationX = 0
let reducedMotion = false
let disposables: THREE.BufferGeometry[] = []
let materials: THREE.Material[] = []

function createCharacter() {
  const root = new THREE.Group()
  const sphereGeometry = new THREE.SphereGeometry(1, 48, 32)
  disposables.push(sphereGeometry)

  const material = (color: number, roughness = 0.36, metalness = 0.02) => {
    const value = new THREE.MeshStandardMaterial({ color, roughness, metalness })
    materials.push(value)
    return value
  }

  const hoodMaterial = material(0x29232d, 0.3)
  const hoodLight = material(0x433a46, 0.34)
  const skinMaterial = material(0xffd9d3, 0.42)
  const hairMaterial = material(0x39232b, 0.27)
  const hairLight = material(0x68434a, 0.3)
  const creamMaterial = material(0xfff8ef, 0.42)
  const irisMaterial = material(0x4e3442, 0.22)
  const pupilMaterial = material(0x201b25, 0.18)
  const mouthMaterial = material(0xc7536e, 0.4)
  const goldMaterial = material(0xffc94f, 0.26, 0.04)
  const footMaterial = material(0xffc447, 0.32)
  const blushMaterial = new THREE.MeshStandardMaterial({
    color: 0xf28b9c,
    roughness: 0.48,
    transparent: true,
    opacity: 0.58,
    depthWrite: false,
  })
  const ringMaterial = material(0xc9c5cd, 0.21, 0.72)
  materials.push(blushMaterial)

  const ellipsoid = (
    parent: THREE.Object3D,
    surface: THREE.Material,
    position: [number, number, number],
    scale: [number, number, number],
    rotationZ = 0,
  ) => {
    const mesh = new THREE.Mesh(sphereGeometry, surface)
    mesh.position.set(...position)
    mesh.scale.set(...scale)
    mesh.rotation.z = rotationZ
    mesh.castShadow = true
    mesh.receiveShadow = true
    parent.add(mesh)
    return mesh
  }

  // Rounded penguin suit, belly, flippers, feet and the little tail behind it.
  ellipsoid(root, hoodMaterial, [0, 1.03, -0.04], [0.74, 0.94, 0.54])
  ellipsoid(root, hoodMaterial, [0, 1.05, -0.48], [0.31, 0.5, 0.34])
  ellipsoid(root, creamMaterial, [0, 1.06, 0.43], [0.53, 0.7, 0.2])

  const makeFlipper = (side: -1 | 1) => {
    const pivot = new THREE.Group()
    pivot.position.set(side * 0.53, 1.39, 0.08)
    root.add(pivot)
    ellipsoid(pivot, hoodLight, [side * 0.14, -0.2, 0.02], [0.28, 0.54, 0.29], side * -0.24)
    return pivot
  }

  const leftFlipper = makeFlipper(-1)
  const rightFlipper = makeFlipper(1)

  for (const side of [-1, 1] as const) {
    ellipsoid(root, footMaterial, [side * 0.26, 0.13, 0.24], [0.3, 0.14, 0.4])
    for (let toe = -1; toe <= 1; toe += 1) {
      ellipsoid(root, goldMaterial, [side * 0.26 + toe * 0.1, 0.12, 0.51], [0.1, 0.08, 0.16])
    }
  }

  // The hood frames a round face. Its white patches and beak read as the penguin hood.
  ellipsoid(root, hoodMaterial, [0, 2.43, -0.05], [0.98, 0.94, 0.72])
  ellipsoid(root, skinMaterial, [0, 2.31, 0.51], [0.68, 0.65, 0.31])
  for (const side of [-1, 1] as const) {
    ellipsoid(root, creamMaterial, [side * 0.5, 2.99, 0.51], [0.155, 0.14, 0.08], side * -0.12)
    ellipsoid(root, pupilMaterial, [side * 0.5, 2.99, 0.585], [0.065, 0.083, 0.03])
    ellipsoid(root, creamMaterial, [side * 0.48, 3.03, 0.61], [0.025, 0.03, 0.012])
  }
  ellipsoid(root, goldMaterial, [0, 2.91, 0.65], [0.24, 0.12, 0.16])

  // Sculpted cap and fringe sit in front of the face, with a small highlight on each lock.
  ellipsoid(root, hairMaterial, [0, 2.71, 0.67], [0.69, 0.42, 0.22])
  const fringeShape = new THREE.Shape()
  fringeShape.moveTo(-0.62, 0.18)
  fringeShape.bezierCurveTo(-0.48, 0.46, 0.4, 0.46, 0.62, 0.18)
  fringeShape.lineTo(0.55, -0.17)
  fringeShape.lineTo(0.34, -0.02)
  fringeShape.lineTo(0.16, -0.23)
  fringeShape.lineTo(0.02, -0.04)
  fringeShape.lineTo(-0.2, -0.22)
  fringeShape.lineTo(-0.36, -0.01)
  fringeShape.lineTo(-0.57, -0.19)
  fringeShape.closePath()
  const fringeGeometry = new THREE.ExtrudeGeometry(fringeShape, {
    depth: 0.075,
    bevelEnabled: true,
    bevelSegments: 3,
    steps: 1,
    bevelSize: 0.025,
    bevelThickness: 0.025,
    curveSegments: 12,
  })
  disposables.push(fringeGeometry)
  const fringe = new THREE.Mesh(fringeGeometry, hairMaterial)
  fringe.position.set(0, 2.46, 0.78)
  fringe.castShadow = true
  root.add(fringe)
  for (const side of [-1, 1] as const) {
    ellipsoid(root, hairLight, [side * 0.31, 2.78, 0.86], [0.035, 0.19, 0.018], side * 0.42)
  }

  // Big glossy eyes, tiny mouth and soft cheeks.
  for (const side of [-1, 1] as const) {
    const eye = new THREE.Group()
    eye.position.set(side * 0.255, 2.31, 0.79)
    root.add(eye)
    ellipsoid(eye, creamMaterial, [0, 0, 0], [0.16, 0.205, 0.075])
    ellipsoid(eye, irisMaterial, [side * 0.012, -0.005, 0.06], [0.112, 0.15, 0.055])
    ellipsoid(eye, pupilMaterial, [side * 0.014, 0.005, 0.096], [0.074, 0.11, 0.035])
    ellipsoid(eye, creamMaterial, [-0.035, 0.06, 0.126], [0.035, 0.045, 0.018])
    ellipsoid(eye, creamMaterial, [0.035, -0.055, 0.126], [0.015, 0.018, 0.012])
    ellipsoid(root, blushMaterial, [side * 0.43, 2.08, 0.72], [0.13, 0.065, 0.025], side * -0.12)
  }
  const mouthShape = new THREE.Shape()
  mouthShape.moveTo(-0.095, 0.055)
  mouthShape.bezierCurveTo(-0.1, 0.16, 0.1, 0.16, 0.095, 0.055)
  mouthShape.bezierCurveTo(0.085, -0.045, 0.035, -0.12, 0, -0.12)
  mouthShape.bezierCurveTo(-0.045, -0.1, -0.085, -0.04, -0.095, 0.055)
  mouthShape.closePath()
  const mouthGeometry = new THREE.ExtrudeGeometry(mouthShape, {
    depth: 0.028,
    bevelEnabled: true,
    bevelSegments: 2,
    steps: 1,
    bevelSize: 0.012,
    bevelThickness: 0.01,
    curveSegments: 12,
  })
  disposables.push(mouthGeometry)
  const mouth = new THREE.Mesh(mouthGeometry, mouthMaterial)
  mouth.position.set(0, 2.0, 0.82)
  root.add(mouth)

  // A small silver ring gives the costume the recognizable collar detail.
  const ringGeometry = new THREE.TorusGeometry(0.135, 0.032, 14, 40)
  disposables.push(ringGeometry)
  const collarRing = new THREE.Mesh(ringGeometry, ringMaterial)
  collarRing.position.set(0, 1.77, 0.62)
  collarRing.rotation.x = 0.12
  collarRing.castShadow = true
  root.add(collarRing)

  // Soft contact shadow under the feet.
  const shadowGeometry = new THREE.CircleGeometry(0.92, 64)
  disposables.push(shadowGeometry)
  const shadowMaterial = new THREE.MeshBasicMaterial({
    color: 0x77647d,
    transparent: true,
    opacity: 0.13,
    depthWrite: false,
  })
  materials.push(shadowMaterial)
  const shadow = new THREE.Mesh(shadowGeometry, shadowMaterial)
  shadow.rotation.x = -Math.PI / 2
  shadow.position.set(0, 0.035, 0)
  shadow.scale.set(1.22, 0.64, 1)
  root.add(shadow)

  return { root, leftFlipper, rightFlipper }
}

function resizeScene() {
  if (!canvas.value || !renderer || !camera) return
  const { width, height } = canvas.value.getBoundingClientRect()
  if (width === 0 || height === 0) return
  renderer.setSize(width, height, false)
  camera.aspect = width / height
  camera.updateProjectionMatrix()
}

function startScene() {
  if (!canvas.value) return

  try {
    renderer = new THREE.WebGLRenderer({
      canvas: canvas.value,
      alpha: true,
      antialias: true,
      powerPreference: 'high-performance',
    })
  } catch {
    return
  }

  scene = new THREE.Scene()
  camera = new THREE.PerspectiveCamera(31, 1, 0.1, 40)
  camera.position.set(0, 1.78, 8.2)
  camera.lookAt(0, 1.75, 0)

  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.75))
  renderer.outputColorSpace = THREE.SRGBColorSpace
  renderer.toneMapping = THREE.ACESFilmicToneMapping
  renderer.toneMappingExposure = 1.12
  renderer.setClearColor(0x000000, 0)

  scene.add(new THREE.HemisphereLight(0xfff5f4, 0x6b526d, 2.15))
  const keyLight = new THREE.DirectionalLight(0xfff4e8, 3.2)
  keyLight.position.set(-3.5, 5.5, 5)
  scene.add(keyLight)
  const rimLight = new THREE.DirectionalLight(0xd8b8ff, 2.2)
  rimLight.position.set(4, 3.2, -3)
  scene.add(rimLight)
  const fillLight = new THREE.PointLight(0xffb4c9, 1.2, 9)
  fillLight.position.set(1.5, 1.7, 3)
  scene.add(fillLight)

  const model = createCharacter()
  character = model.root
  scene.add(character)
  character.rotation.y = rotationY
  resizeScene()
  resizeObserver = new ResizeObserver(resizeScene)
  resizeObserver.observe(canvas.value)

  reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  const clock = new THREE.Clock()
  sceneReady.value = true

  const render = () => {
    if (!renderer || !scene || !camera || !character) return
    const elapsed = clock.getElapsedTime()
    if (!reducedMotion && !dragging.value) {
      character.position.y = Math.sin(elapsed * 1.25) * 0.055
      character.rotation.y += (rotationY + Math.sin(elapsed * 0.42) * 0.075 - character.rotation.y) * 0.028
      character.rotation.x += (rotationX + Math.sin(elapsed * 0.68) * 0.018 - character.rotation.x) * 0.035
      model.leftFlipper.rotation.z = -0.1 + Math.sin(elapsed * 1.6) * 0.035
      model.rightFlipper.rotation.z = 0.1 + Math.sin(elapsed * 1.6 + 1.4) * 0.035
    } else if (!dragging.value) {
      character.rotation.y += (rotationY - character.rotation.y) * 0.07
      character.rotation.x += (rotationX - character.rotation.x) * 0.07
    }
    renderer.render(scene, camera)
    animationFrame = window.requestAnimationFrame(render)
  }
  render()
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0) return
  dragging.value = true
  pointerId = event.pointerId
  previousPointerX = event.clientX
  previousPointerY = event.clientY
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}

function onPointerMove(event: PointerEvent) {
  if (!dragging.value || pointerId !== event.pointerId) return
  rotationY = THREE.MathUtils.clamp(rotationY + (event.clientX - previousPointerX) * 0.009, -1.2, 1.2)
  rotationX = THREE.MathUtils.clamp(rotationX - (event.clientY - previousPointerY) * 0.004, -0.22, 0.22)
  previousPointerX = event.clientX
  previousPointerY = event.clientY
  if (character) {
    character.rotation.y = rotationY
    character.rotation.x = rotationX
  }
}

function onPointerUp(event: PointerEvent) {
  if (pointerId !== event.pointerId) return
  const element = event.currentTarget as HTMLElement
  if (element.hasPointerCapture(event.pointerId)) element.releasePointerCapture(event.pointerId)
  dragging.value = false
  pointerId = null
}

function onPointerLeave() {
  if (dragging.value) return
  rotationX *= 0.6
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault()
    rotationY = THREE.MathUtils.clamp(rotationY + (event.key === 'ArrowLeft' ? -0.4 : 0.4), -1.2, 1.2)
  } else if (event.key === 'Home') {
    event.preventDefault()
    rotationY = -0.12
    rotationX = 0
  }
}

onMounted(() => {
  startScene()
})

onBeforeUnmount(() => {
  window.cancelAnimationFrame(animationFrame)
  resizeObserver?.disconnect()
  renderer?.dispose()
  disposables.forEach((geometry) => geometry.dispose())
  materials.forEach((surface) => surface.dispose())
  renderer = null
  scene = null
  camera = null
  character = null
  resizeObserver = null
})
</script>

<style scoped>
.gugu-scene {
  position: absolute;
  inset: 0;
  z-index: 2;
  cursor: grab;
  touch-action: pan-y;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}

.gugu-scene.is-dragging {
  cursor: grabbing;
}

.gugu-scene:focus-visible {
  outline: 2px solid #b979cb;
  outline-offset: -3px;
  border-radius: 28px;
}

canvas,
.gugu-scene > img {
  display: block;
  width: 100%;
  height: 100%;
}

.gugu-scene > img {
  object-fit: contain;
  filter: drop-shadow(0 24px 26px #4d344e28);
}
</style>
