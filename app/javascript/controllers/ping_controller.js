import { Controller } from "@hotwired/stimulus"

export default class extends Controller {
  static targets = ["output"]

  async check() {
    const response = await fetch("/api/v1/health")
    const data = await response.json()
    this.outputTarget.textContent = JSON.stringify(data, null, 2)
    this.outputTarget.classList.remove("hidden")
  }
}
