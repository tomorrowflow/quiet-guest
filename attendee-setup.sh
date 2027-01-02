#!/usr/bin/env bash
# Sets up Attendee for recording online meetings, see docker-compose.attendee.yml.
# Safe to run again: existing secrets and the API key are kept.
set -euo pipefail
cd "$(dirname "$0")"

compose() { docker compose -f docker-compose.local.yml -f docker-compose.attendee.yml "$@"; }
random() { openssl rand -hex "$1"; }

if [ ! -f .attendee.env ]; then
	(
		umask 077
		cat > .attendee.env <<-EOF
			# Created by attendee-setup.sh. Keep it: without these keys Attendee cannot read its data.
			CREDENTIALS_ENCRYPTION_KEY=$(openssl rand -base64 32 | tr '+/' '-_')
			DJANGO_SECRET_KEY=$(random 32)
			POSTGRES_PASSWORD=$(random 16)
			AWS_ACCESS_KEY_ID=$(random 10)
			AWS_SECRET_ACCESS_KEY=$(random 20)
		EOF
	)
fi

source=${ATTENDEE_SOURCE:-../attendee}
[ -e "$source" ] || git clone https://github.com/tomorrowflow/attendee.git "$source"
docker image inspect attendee-local:latest > /dev/null 2>&1 || compose build attendee
compose up -d --no-deps attendee-postgres attendee-redis attendee-storage attendee

echo "Waiting for Attendee..."
for _ in $(seq 60); do
	compose exec -T attendee python manage.py migrate --check > /dev/null 2>&1 && ready=1 && break
	sleep 2
done
[ "${ready:-}" ] || { echo "Attendee did not start, see: docker logs quiet-guest-attendee" >&2; exit 1; }

compose exec -T attendee python - <<-'EOF'
	import os, time, boto3
	s3 = boto3.client("s3", endpoint_url=os.environ["AWS_ENDPOINT_URL"])
	bucket = os.environ["AWS_RECORDING_STORAGE_BUCKET_NAME"]
	for attempt in range(30):
	    try:
	        if bucket not in [b["Name"] for b in s3.list_buckets()["Buckets"]]:
	            s3.create_bucket(Bucket=bucket)
	        break
	    except Exception:
	        if attempt == 29:
	            raise
	        time.sleep(2)
EOF

if ! grep -q '^ATTENDEE_API_KEY=.' .attendee.env; then
	key=$(compose exec -T attendee python manage.py shell -c '
from accounts.models import Organization
from bots.models import ApiKey, Project
organization, _ = Organization.objects.get_or_create(name="Whishper")
project, _ = Project.objects.get_or_create(name="Whishper", organization=organization)
print("KEY:" + ApiKey.create(project=project, name="whishper", created_by=None)[1])' | sed -n 's/^KEY://p')
	[ -n "$key" ] || { echo "Could not create the API key" >&2; exit 1; }
	echo "ATTENDEE_API_KEY=$key" >> .attendee.env
fi

compose up -d --no-deps attendee-worker attendee-scheduler
echo "Attendee is ready. Connect Quiet Guest to it with:"
echo "  docker compose -f docker-compose.local.yml -f docker-compose.attendee.yml up -d"
