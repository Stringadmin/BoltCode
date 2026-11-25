export async function afterDialogExit(event: Event, reset: () => void) {
  const dialog = event.currentTarget as HTMLDialogElement
  await Promise.allSettled(dialog.getAnimations().map(animation => animation.finished))
  if (!dialog.open) reset()
}
