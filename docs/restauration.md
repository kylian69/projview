# Sauvegarde et restauration du serveur

Toutes les données de projview sont dans une seule base SQLite : `projview.db`, dans le volume Docker `projview_projview-data` de la VM 104 « Docker » (pve3, 192.168.1.21). Les jetons et le PIN sont dans `/root/projview/.env` et `tunnel.env`, et leur source est Vault (`secret/projview/server`).

Sur la VM 104, Docker est installé dans `/home/docker-data` et non dans `/var/lib/docker`. Le fichier de la base est donc :

```
/home/docker-data/volumes/projview_projview-data/_data/projview.db
                                                 (+ projview.db-wal, projview.db-shm)
```

`/home` est la partition `sda8` (54,7 Go) du disque de la VM.

## Ce qui est sauvegardé

| Sauvegarde | Contenu | Fréquence et durée | Cohérence |
| --- | --- | --- | --- |
| Proxmox Backup Server | la VM 104 entière | chaque nuit à 02:00 ; 7 jours, 4 semaines, 3 mois ; magasin chiffré, vérifié chaque jour | avec l'agent QEMU depuis le 17/12/2026 : système de fichiers gelé pendant la prise. Sans lui, comme après une coupure de courant : SQLite en mode WAL s'en relève et ne perd que les dernières secondes |
| `/root/projview/sauvegardes/` | la base seule, avant chaque `deploy.sh` | les 5 dernières, droits 600 | copie cohérente (`VACUUM INTO`) |

Une sauvegarde PBS contient aussi tous les autres services de la VM 104 : lume, pfm, obsidian, termix, etc.

## Quelle restauration choisir

- **Base abîmée ou mauvaise donnée, juste après un déploiement :** la copie de `sauvegardes/` (A). C'est la plus rapide, et elle ne dépend pas du PBS.
- **Base abîmée, retour à une nuit précise :** restauration de fichiers depuis le PBS (B).
- **VM 104 perdue :** restauration de la VM entière (C).

Dans tous les cas, faire d'abord une copie de la base actuelle, même abîmée :

```sh
cd /root/projview
mkdir -p copie && chmod 777 copie
docker run --rm -v projview_projview-data:/data -v "$PWD/copie":/copie \
  ghcr.io/kylian69/projview-server:"$(sed -n 's/^PROJVIEW_IMAGE_TAG=//p' .env)" \
  backup /data/projview.db /copie/avant-restauration-$(date +%F-%H%M).db
```

## A. Depuis une copie de `sauvegardes/`

Le nom du fichier indique l'image qui tournait avant le déploiement : `projview-AAAAMMJJ-HHMMSS-<tag>.db`.

```sh
cd /root/projview
docker compose stop projview
V=/home/docker-data/volumes/projview_projview-data/_data
cp sauvegardes/projview-AAAAMMJJ-HHMMSS-<tag>.db "$V/projview.db"
rm -f "$V/projview.db-wal" "$V/projview.db-shm"   # le WAL appartient à l'ancienne base
chown 65532:65532 "$V/projview.db" && chmod 644 "$V/projview.db"
docker run --rm -v projview_projview-data:/data alpine sh -c \
  'apk add -q sqlite && sqlite3 /data/projview.db "PRAGMA integrity_check; SELECT max(version) FROM schema_migrations"'
docker compose start projview
curl -s localhost:8090/api/health
```

Si la copie date d'avant une migration, elle a un schéma plus ancien que l'image en service. Ce n'est pas un problème, car l'image refait les migrations au démarrage. Pour revenir aussi à l'ancienne image : `./deploy.sh --rollback`.

## B. La base seule, depuis le PBS

1. Dans Proxmox, ouvrir VM 104 → Sauvegarde, choisir la sauvegarde de la nuit voulue, puis « Restauration de fichier ».
2. Ouvrir le disque, puis la partition de `/home` (la plus grande, 54,7 Go). Aller dans `docker-data/volumes/projview_projview-data/_data/`.
3. Télécharger **ensemble** `projview.db` et `projview.db-wal` s'il existe. Sans agent QEMU, les dernières écritures sont dans le WAL, et les deux fichiers doivent venir de la même sauvegarde. `projview.db-shm` n'est pas utile.
4. Les copier sur la VM 104, par exemple dans `/root/projview/restauration/`. Puis :

```sh
cd /root/projview
docker compose stop projview
V=/home/docker-data/volumes/projview_projview-data/_data
rm -f "$V/projview.db-shm" "$V/projview.db-wal"
cp restauration/projview.db "$V/"
[ -f restauration/projview.db-wal ] && cp restauration/projview.db-wal "$V/"
chown 65532:65532 "$V"/projview.db* && chmod 644 "$V"/projview.db*
docker run --rm -v projview_projview-data:/data alpine sh -c \
  'apk add -q sqlite && sqlite3 /data/projview.db "PRAGMA integrity_check; SELECT max(version) FROM schema_migrations"'
docker compose start projview
curl -s localhost:8090/api/health
rm -rf restauration
```

`integrity_check` doit répondre `ok`. Au premier accès, SQLite rejoue le WAL dans la base.

## C. La VM entière, depuis le PBS

À faire depuis Proxmox (pve3), quand la VM 104 est perdue ou inutilisable.

- **Remplacer la VM 104 :** l'arrêter, puis restaurer la sauvegarde sur le même numéro (104). Au démarrage, tous ses services repartent, projview compris, avec l'état de la nuit.
- **Restaurer à côté** (nouveau numéro, par exemple 9104) : **démarrer sans réseau.** Dans « Matériel », décocher la carte réseau (`link_down=1`) avant le premier démarrage. Sinon, la copie reprend l'adresse 192.168.1.21 et ses conteneurs `cloudflared` se connectent aux tunnels de production (projview, lume, obsidian, pfm) et servent des données d'hier.

## Essai de restauration (à faire une fois, puis après tout changement du PBS)

Fait le 17/12/2026 par restauration de fichiers (méthode B), faute de place sur pve3 pour une VM d'essai : `projview.db` et `projview.db-wal` téléchargés depuis la sauvegarde de la nuit, puis vérifiés sur une copie (`integrity_check`, schéma, dernier événement, comparaison avec la production). C'est l'essai le plus simple ; la VM d'essai ci-dessous ne sert que si l'on veut aussi vérifier le démarrage de la VM.

But : prouver qu'une sauvegarde de la nuit redonne une base saine, sans toucher à la production.

1. Restaurer la dernière sauvegarde de la VM 104 sous un nouveau numéro, sur pve3, **sans la démarrer**.
2. Avant le premier démarrage, couper la carte réseau (`link_down=1`). Le démarrage automatique doit être désactivé.
3. Démarrer, puis ouvrir la console Proxmox et se connecter en `root`. Arrêter les conteneurs de la copie (`docker stop $(docker ps -q)`) pour qu'ils n'écrivent pas. Puis :

```sh
V=/home/docker-data/volumes/projview_projview-data/_data
ls -la "$V"
docker run --rm -v projview_projview-data:/data alpine sh -c \
  'apk add -q sqlite && sqlite3 /data/projview.db "PRAGMA integrity_check; SELECT max(version) FROM schema_migrations; SELECT max(ts) FROM events"'
```

   Sans réseau, `apk add` échoue. Dans ce cas, lancer `docker run --rm -v projview_projview-data:/data ghcr.io/kylian69/projview-server:<tag> backup /data/projview.db /data/verif.db`. La copie réussit si la base est lisible, et `ls` donne sa taille.

4. Attendu :
   - `ok` ;
   - le schéma de la production ;
   - un dernier événement juste avant 02:00 la nuit de la sauvegarde.
5. Arrêter puis supprimer la VM d'essai.
6. Noter la date, la sauvegarde utilisée et le résultat dans `docs/avancement.md`.

## Agent invité QEMU

Installé et activé le 17/12/2026. La procédure ci-dessous sert pour une autre VM ou après une réinstallation. Tous les services de la VM sont coupés pendant l'arrêt et le démarrage.

`apt` a besoin de créer des fichiers dans `/var` (2,4 Go, 162 000 inodes). Le 17/12/2026, k3s les avait tous pris (un pod en boucle de redémarrage) ; il est maintenant arrêté et désactivé sur la VM 104. Vérifier avec `df -i /var`.

1. Sur la VM 104 : `apt install qemu-guest-agent`.
2. Dans Proxmox, ouvrir VM 104 → Options → « QEMU Guest Agent » → activé. Le gel du système de fichiers pendant la sauvegarde est inclus.
3. **Arrêter** la VM puis la **démarrer** depuis Proxmox. Un redémarrage depuis la VM n'ajoute pas le port de l'agent.
4. Vérifier :
   - `qm agent 104 ping` sur pve3 ne renvoie rien (c'est le cas normal) ;
   - `systemctl is-active qemu-guest-agent` renvoie `active` sur la VM 104 ;
   - la sauvegarde suivante mentionne `issuing guest-agent 'fs-freeze' command` dans son journal.
