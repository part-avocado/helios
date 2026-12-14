// A project card's page, at /c/{id}: the card's image, which can be saved as
// a PNG to post anywhere, and its link. The image is the server's
// (/api/public/v1/cards/{id}.svg), so the page and a README show the same card.
const id = location.pathname.split('/').pop()
const img = $('card')
img.src = `/api/public/v1/cards/${encodeURIComponent(id)}.svg`
img.alt = document.title
img.addEventListener('error', () => {
	img.hidden = $('card-actions').hidden = true
	$('card-gone').hidden = false
})

function $(id) {
	return document.getElementById(id)
}

// Save image draws the card at twice its size and downloads it as a PNG, which every site and chat app takes.
$('card-save').addEventListener('click', async () => {
	await img.decode()
	const canvas = document.createElement('canvas')
	canvas.width = img.naturalWidth * 2
	canvas.height = img.naturalHeight * 2
	canvas.getContext('2d').drawImage(img, 0, 0, canvas.width, canvas.height)
	const a = document.createElement('a')
	a.href = canvas.toDataURL('image/png')
	a.download = `helios-${id}.png`
	a.click()
})

$('card-copy').addEventListener('click', async (e) => {
	try {
		await navigator.clipboard.writeText(location.href)
		e.target.textContent = t('common.copied')
	} catch {
		e.target.textContent = t('common.selectAndCopy')
	}
	setTimeout(() => (e.target.textContent = t('card.copyLink')), 1500)
})
