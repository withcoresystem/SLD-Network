import { mount } from 'svelte'
import App from './App.svelte'
import '@fontsource/ibm-plex-sans/400.css'
import '@fontsource/ibm-plex-sans/500.css'
import '@fontsource/ibm-plex-sans/600.css'
import '@fontsource/ibm-plex-sans/700.css'
import '@fontsource/ibm-plex-mono/400.css'
import 'carbon-components-svelte/css/g10.css'
import './fonts.css'
import './app.css'
import './designer-pwa.css'

const app = mount(App, { target: document.getElementById('app')! })

export default app
