import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { desktop, openLinksOutside } from './lib/desktop'

if (desktop) openLinksOutside()

const app = mount(App, { target: document.getElementById('app')! })

export default app
