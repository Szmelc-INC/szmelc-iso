#!/bin/bash
echo "Starting Build Process"

# STATUS
echo "DEVEL STATUS:"
zsh .build-scripts/devel.sh --status
sleep 2

echo "Running" $0 "as" $USER | boxes -d warning
sleep 1
# Cleanup
sudo rm -fr /var/tmp/work
sudo rm -fr /var/tmp/out
sleep 1
# populate
sudo mkdir -p /var/tmp/work
sudo mkdir -p /var/tmp/out
sleep 1

figlet "Building"
sudo mkarchiso -v -w /var/tmp/work -o /var/tmp/out .
sleep 1

figlet "Complete:"
bsdtar -tf /var/tmp/out/*.iso | grep airootfs.sfs 
sleep 3
