export class SilentResizeObserver {
  observed = 0
  observe(): void {
    this.observed += 1
  }
  unobserve(): void {
    this.observed -= 1
  }
  disconnect(): void {
    this.observed = 0
  }
}
