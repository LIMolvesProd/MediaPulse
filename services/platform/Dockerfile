FROM php:8.5.12-apache-bookworm AS php-runtime

RUN apt-get update \
    && apt-get install -y --no-install-recommends libpq-dev librdkafka-dev \
    && docker-php-ext-install pdo_pgsql sockets pcntl \
    && pecl install apcu-5.1.28 rdkafka-6.0.5 \
    && docker-php-ext-enable apcu rdkafka \
    && a2enmod rewrite \
    && rm -rf /tmp/pear /var/lib/apt/lists/*

WORKDIR /var/www/html

FROM php-runtime AS dependencies

COPY --from=composer:2.10.2 /usr/bin/composer /usr/local/bin/composer

RUN apt-get update \
    && apt-get install -y --no-install-recommends unzip \
    && rm -rf /var/lib/apt/lists/*

COPY composer.json composer.lock ./
RUN composer install --no-dev --no-interaction --no-scripts --no-autoloader --prefer-dist

COPY . .
RUN composer dump-autoload --no-dev --classmap-authoritative

FROM php-runtime

COPY --from=dependencies /var/www/html /var/www/html
COPY docker/apache.conf /etc/apache2/sites-available/000-default.conf

RUN chown -R www-data:www-data storage bootstrap/cache
