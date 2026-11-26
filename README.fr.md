<table width="100%">
  <tr>
    <td width="300" align="left" valign="top">
      <a href="README-CYLINK.md">Guide d’intégration (anglais)</a><br>
      <a href="https://github.com/MrMybal/CyLink-Synchting">Dépôt</a><br>
      <a href="https://docs.syncthing.net/">Manuel Syncthing (anglais)</a><br><br>
      <sub>README</sub><br>
      <a href="README.md">English</a> · <a href="README.fr.md">Français</a>
    </td>
    <td width="400" align="center" valign="middle">
      <strong>CyLink-Syncthing</strong><br><sub>Moteur Syncthing · canal CyLink · API C</sub>
    </td>
    <td width="300" align="right" valign="top">
      <p><sub>Licence de l’application et de la bibliothèque</sub><br><a href="LICENSE"><strong>MPL-2.0</strong></a></p>
      <p><sub>Version</sub><br><a href="VERSION.fr.md"><strong>v2.1.7-cylink.2</strong></a><br><strong>DISTRIBUÉ EN SOURCES</strong></p>
      <p><sub>Syncthing v2.1.7 · ABI C 1</sub></p>
    </td>
  </tr>
</table>

<h1 align="center">CyLink-Syncthing</h1>

Le composant Syncthing utilisé par [CyLink](https://github.com/MrMybal/CyLink). Il ajoute un canal de données applicatives aux connexions existantes entre appareils et expose le moteur sous forme de bibliothèque partagée pour les applications hôtes.

> **DISTRIBUÉ EN SOURCES · v2.1.7-cylink.2**
>
> Compilez la branche `cylink`. Cette publication contient le code source ; elle ne fournit pas de paquet CyLink précompilé et ne définit pas de statut de version stable. Consultez les [changements et limites connues](VERSION.fr.md).

## À propos de CyLink-Syncthing

CyLink peut transporter ses propres messages applicatifs dans les connexions BEP utilisées pour la synchronisation des fichiers. Le canal suit les mécanismes de Syncthing : découverte des appareils, connexions directes TCP/QUIC, traversée de NAT et relais.

Une application hôte peut exécuter Syncthing dans son propre processus grâce à `cysyncthing`. L’API REST, le pont CyLink et les journaux sont alors accessibles par des connexions en mémoire. Syncthing ouvre toujours les connexions réseau nécessaires à la découverte et à la synchronisation.

L’interface web existante de Syncthing reste disponible. Les appareils utilisant une version officielle continuent à synchroniser les fichiers ; les données applicatives CyLink nécessitent un pair compatible. Consultez le [guide d’intégration en anglais](README-CYLINK.md) et l’[interface C](cmd/libsyncthing/cysyncthing.h).

## Fonctionnalités

- **Canal applicatif** : messages opaques transportés par le type BEP `0x4359`, avec rappels de connexion et de réception.
- **Suivi des appareils** : notifications de connexion, de déconnexion et de réception de données applicatives.
- **Deux modes de pont** : un pont TCP local authentifié pour un processus séparé, ou des connexions en mémoire pour un moteur intégré.
- **ABI C 1** : génération d’identité, démarrage, arrêt, état, versions et entrées/sorties avec délais d’attente.
- **Transport partagé** : synchronisation des fichiers et messages applicatifs utilisent le transport déjà établi par Syncthing.

---

## Installation

Ce dépôt est distribué en sources. Utilisez l’exécutable pour superviser Syncthing comme processus, ou compilez la bibliothèque partagée pour l’intégrer dans CyLink.

Dans un dépôt CyLink existant, le script `tools/build_syncthing.py` compile cette variante et installe le moteur avec ses notices et sa référence de source. Les étapes manuelles ci-dessous s’exécutent depuis ce dépôt.

## Sources, compilation et bibliothèques nécessaires

### Prérequis

- Go **1.26.2 ou ultérieur**, conformément à [go.mod](go.mod).
- Git pour récupérer la branche `cylink`.
- Un compilateur C compatible avec la cible pour les bibliothèques partagées `cgo` ; l’exemple Windows utilise llvm-mingw.
- Les modules Go de [go.mod](go.mod) et [go.sum](go.sum). Conservez le chemin de module `github.com/syncthing/syncthing`, utilisé par les imports du code.

### Récupérer les sources

```sh
git clone --branch cylink https://github.com/MrMybal/CyLink-Synchting.git
cd CyLink-Synchting
```

### Compiler et lancer l’exécutable

```sh
go run build.go -version v2.1.7-cylink.2 build syncthing
```

L’exécutable est créé dans `bin/`. Sous Windows, lancez `./bin/syncthing.exe serve` ; sous Linux ou macOS, lancez `./bin/syncthing serve`. Le [guide de démarrage Syncthing en anglais](https://docs.syncthing.net/intro/getting-started.html) explique l’association des appareils et des dossiers.

Pour utiliser le pont CyLink avec un processus séparé, l’hôte définit `CYLINK_BRIDGE_ADDRESS` avec une adresse numérique de boucle locale et un port, puis `CYLINK_BRIDGE_TOKEN` avec un secret généré d’au moins 16 octets. Le protocole du pont est décrit dans [lib/cylinkbridge/bridge.go](lib/cylinkbridge/bridge.go).

<details>
<summary>Compiler la bibliothèque partagée sous Windows avec PowerShell</summary>

Rendez Go et llvm-mingw accessibles dans `PATH`, puis exécutez :

```powershell
go run build.go assets
$env:CGO_ENABLED = "1"
$env:CC = "x86_64-w64-mingw32-clang"
go build -trimpath -buildmode=c-shared -ldflags "-s -w -X github.com/syncthing/syncthing/lib/build.Version=v2.1.7-cylink.2" -o bin/cysyncthing.dll ./cmd/libsyncthing
```

Utilisez [cysyncthing.h](cmd/libsyncthing/cysyncthing.h) comme interface publique. Sous Linux ou macOS, choisissez le compilateur C correspondant et le nom de sortie adapté (`libcysyncthing.so` ou `libcysyncthing.dylib`) ; les compilations pour une cible particulière nécessitent la chaîne d’outils correspondante.

L’hôte fournit un dossier de données et les paramètres d’exécution à `cyst_start`, obtient les connexions API/pont/journaux avec `cyst_dial` et libère les chaînes retournées avec `cyst_free`. Un processus ne peut héberger qu’une seule instance Syncthing.

</details>

---

## Licence

CyLink-Syncthing et les fichiers d’intégration ajoutés utilisent la [Mozilla Public License 2.0](LICENSE). Conservez le fichier amont [AUTHORS](AUTHORS) et les notices des sources. Lors de la redistribution de binaires, fournissez les sources correspondantes couvertes par la MPL et les notices requises.

### Composants principaux du moteur et de la compilation

| Bibliothèque · sources | Licence · texte | Utilisation / périmètre |
| --- | --- | --- |
| [Syncthing v2.1.7](https://github.com/syncthing/syncthing/tree/v2.1.7) | [MPL-2.0](LICENSE) | Moteur de synchronisation et base de cette variante. |
| [quic-go](https://github.com/quic-go/quic-go) | [MIT](https://github.com/quic-go/quic-go/blob/v0.63.0/LICENSE) | Transport QUIC entre appareils. |
| [Protocol Buffers pour Go](https://github.com/protocolbuffers/protobuf-go) | [BSD-3-Clause](https://github.com/protocolbuffers/protobuf-go/blob/v1.36.12/LICENSE) | Encodage des messages BEP et des données applicatives opaques. |
| [LZ4 pour Go](https://github.com/pierrec/lz4) | [BSD-3-Clause](https://github.com/pierrec/lz4/blob/v4.1.33/LICENSE) | Compression du protocole. |
| [suture](https://github.com/thejerf/suture) | [MIT](https://github.com/thejerf/suture/blob/v4.0.6/LICENSE) | Supervision des services à l’exécution. |
| [flock](https://github.com/gofrs/flock) | [BSD-3-Clause](https://github.com/gofrs/flock/blob/v0.13.1/LICENSE) | Verrouillage du dossier de données. |
| [modernc SQLite](https://gitlab.com/cznic/sqlite) | [BSD-3-Clause](https://gitlab.com/cznic/sqlite/-/blob/v1.60.1/LICENSE), SQLite dans le domaine public | Moteur SQLite par défaut sans cgo. |
| [go-sqlite3](https://github.com/mattn/go-sqlite3) | [MIT](https://github.com/mattn/go-sqlite3/blob/v1.14.52/LICENSE), SQLite dans le domaine public | Moteur SQLite des compilations cgo, dont la bibliothèque partagée. |
| [Go](https://go.dev/) | [BSD-3-Clause et notices des composants](https://go.dev/LICENSE) | Chaîne de compilation et environnement d’exécution Go. |

### Interface web incluse

| Bibliothèque · sources | Licence · texte | Utilisation / périmètre |
| --- | --- | --- |
| [AngularJS](https://github.com/angular/angular.js) et extensions Angular incluses | [MIT et notices des extensions](gui/default/vendor/angular/) | Interface web Syncthing et traductions. |
| [jQuery](https://github.com/jquery/jquery) | [MIT](gui/default/vendor/jquery/LICENSE) | Manipulation du DOM de l’interface web. |
| [Bootstrap](https://github.com/twbs/bootstrap) | [MIT](gui/default/vendor/bootstrap/LICENSE) | Présentation de l’interface web. |
| [Fancytree](https://github.com/mar10/fancytree) | [MIT](gui/default/vendor/fancytree/LICENSE.txt) | Arborescences de dossiers. |
| [Moment.js](https://github.com/moment/moment) | [MIT](gui/default/vendor/moment/LICENSE) | Présentation des dates. |
| [HumanizeDuration.js](https://github.com/EvanHahn/HumanizeDuration.js) | [MIT](gui/default/vendor/HumanizeDuration.js/LICENSE.txt) | Présentation des durées. |
| [Date Range Picker](https://github.com/dangrossman/daterangepicker) | [MIT](gui/default/vendor/daterangepicker/LICENSE) | Sélection de plages de dates. |
| [Fork Awesome](https://github.com/ForkAwesome/Fork-Awesome) | [MIT pour le CSS](gui/default/vendor/fork-awesome/css/LICENSE.txt) · [SIL OFL 1.1 pour les polices](gui/default/vendor/fork-awesome/fonts/LICENSE.txt) | Icônes de l’interface web. |

Cet index des composants ne remplace pas les notices complètes des dépendances. Les autres modules Go et leurs versions figées figurent dans [go.mod](go.mod) et [go.sum](go.sum) ; conservez leurs conditions lors des distributions.

## Références et liens

- [Guide d’intégration en anglais](README-CYLINK.md) · [API C](cmd/libsyncthing/cysyncthing.h).
- [Notes de version et limites](VERSION.fr.md) · [Suivi des problèmes](https://github.com/MrMybal/CyLink-Synchting/issues).
- [CyLink](https://github.com/MrMybal/CyLink) · [Dépôt des sources](https://github.com/MrMybal/CyLink-Synchting).
- [Manuel Syncthing en anglais](https://docs.syncthing.net/) · [README amont original](README-SYNCTHING.md) · [Sources amont](https://github.com/syncthing/syncthing).
