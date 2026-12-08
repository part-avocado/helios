// localSQL runs SQL on the database of a site running on this computer
// (npm run dev): the Rails app's SQLite file, or DATABASE_PATH when set.
import { DatabaseSync } from 'node:sqlite'
import { fileURLToPath } from 'node:url'

export const LOCAL_DB = process.env.DATABASE_PATH || fileURLToPath(new URL('../../server/storage/development.sqlite3', import.meta.url))

export function localSQL(sql: string) {
	const db = new DatabaseSync(LOCAL_DB, { timeout: 5000 })
	try {
		db.exec(sql)
	} finally {
		db.close()
	}
}
