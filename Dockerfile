# The helios website: the Rails app in server/ serving the pages in site/.
#
#   docker build -t helios .
#   docker run -p 8080:8080 -v helios:/data --env-file helios.env helios
#
# Everything it keeps, the SQLite database and every report and record, is
# under /data, so keep that on a volume. See docs/run-server.md for the
# settings. Cloudflare runs this same image as a container (worker/).

FROM ruby:3.4-slim AS build
RUN apt-get update && apt-get install -y --no-install-recommends build-essential && rm -rf /var/lib/apt/lists/*
ENV BUNDLE_DEPLOYMENT=1 BUNDLE_WITHOUT=development:test BUNDLE_PATH=/usr/local/bundle
WORKDIR /app/server
COPY server/Gemfile server/Gemfile.lock ./
RUN bundle install && rm -rf /usr/local/bundle/ruby/*/cache

FROM ruby:3.4-slim
ENV RAILS_ENV=production \
	BUNDLE_DEPLOYMENT=1 BUNDLE_WITHOUT=development:test BUNDLE_PATH=/usr/local/bundle \
	HELIOS_SITE=/app/site \
	DATABASE_PATH=/data/helios.sqlite3 \
	STORAGE_PATH=/data/objects \
	PORT=8080
COPY --from=build /usr/local/bundle /usr/local/bundle
COPY site /app/site
COPY server /app/server
WORKDIR /app/server
RUN useradd --system --uid 1000 helios && mkdir -p /data log tmp && chown -R helios /data log tmp
USER helios
VOLUME /data
EXPOSE 8080
# One process: each account's records are kept in order under a lock in it.
CMD ["bin/rails", "server", "-b", "0.0.0.0"]
